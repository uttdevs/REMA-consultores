package articles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateTables(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS articles (
			id CHAR(36) NOT NULL PRIMARY KEY,
			slug VARCHAR(160) NOT NULL UNIQUE,
			title VARCHAR(160) NOT NULL,
			subtitle VARCHAR(500) NOT NULL,
			content MEDIUMTEXT NOT NULL,
			cover_file_id CHAR(36) NULL,
			status ENUM('draft','published') NOT NULL DEFAULT 'draft',
			author_id CHAR(36) NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			published_at DATETIME NULL,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			INDEX idx_articles_status_published (status,published_at),
			CONSTRAINT fk_articles_author FOREIGN KEY (author_id) REFERENCES usuarios(id) ON DELETE RESTRICT,
			CONSTRAINT fk_articles_cover FOREIGN KEY (cover_file_id) REFERENCES storage_archivos(id) ON DELETE RESTRICT
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS article_archivos (
			article_id CHAR(36) NOT NULL,
			archivo_id CHAR(36) NOT NULL,
			posicion INT UNSIGNED NOT NULL DEFAULT 0,
			creado_en DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (article_id,archivo_id),
			INDEX idx_article_archivos_archivo (archivo_id),
			CONSTRAINT fk_article_archivos_article FOREIGN KEY (article_id) REFERENCES articles(id) ON DELETE CASCADE,
			CONSTRAINT fk_article_archivos_file FOREIGN KEY (archivo_id) REFERENCES storage_archivos(id) ON DELETE RESTRICT
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	}
	for _, statement := range statements {
		if _, err := r.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("no se pudo crear la estructura de artículos: %w", err)
		}
	}
	return nil
}

func (r *Repository) Create(ctx context.Context, article *Article, attachmentIDs []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO articles (id,slug,title,subtitle,content,cover_file_id,status,author_id,published_at)
		 VALUES (?,?,?,?,?,?,?,?,?)`,
		article.ID, article.Slug, article.Title, article.Subtitle, article.Content, article.CoverFileID,
		article.Status, article.AuthorID, article.PublishedAt); err != nil {
		return err
	}
	for i, id := range attachmentIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO article_archivos (article_id,archivo_id,posicion) VALUES (?,?,?)`,
			article.ID, id, i); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) List(ctx context.Context, publishedOnly bool) ([]Article, error) {
	query := `SELECT id,slug,title,subtitle,content,cover_file_id,status,author_id,created_at,published_at,updated_at FROM articles`
	args := []any{}
	if publishedOnly {
		query += ` WHERE status='published' AND published_at IS NOT NULL ORDER BY published_at DESC`
	} else {
		query += ` ORDER BY updated_at DESC`
	}
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	articles := make([]Article, 0)
	for rows.Next() {
		item, err := scanArticle(rows)
		if err != nil {
			return nil, err
		}
		articles = append(articles, item)
	}
	for i := range articles {
		files, err := r.listFiles(ctx, articles[i].ID)
		if err != nil {
			return nil, err
		}
		articles[i].Attachments = files
	}
	return articles, nil
}

func (r *Repository) Get(ctx context.Context, id string) (*Article, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id,slug,title,subtitle,content,cover_file_id,status,author_id,created_at,published_at,updated_at FROM articles WHERE id=?`, id)
	item, err := scanArticle(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	files, err := r.listFiles(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	item.Attachments = files
	return &item, nil
}

func (r *Repository) GetBySlug(ctx context.Context, slug string) (*Article, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id,slug,title,subtitle,content,cover_file_id,status,author_id,created_at,published_at,updated_at FROM articles WHERE slug=?`, slug)
	item, err := scanArticle(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	files, err := r.listFiles(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	item.Attachments = files
	return &item, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanArticle(row scanner) (Article, error) {
	var item Article
	var cover sql.NullString
	var published sql.NullTime
	err := row.Scan(&item.ID, &item.Slug, &item.Title, &item.Subtitle, &item.Content, &cover,
		&item.Status, &item.AuthorID, &item.CreatedAt, &published, &item.UpdatedAt)
	if err != nil {
		return item, err
	}
	if cover.Valid {
		item.CoverFileID = &cover.String
	}
	if published.Valid {
		item.PublishedAt = &published.Time
	}
	return item, nil
}

func (r *Repository) listFiles(ctx context.Context, articleID string) ([]ArticleFile, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT a.archivo_id,f.nombre,f.mime_type,f.tamano_bytes
		 FROM article_archivos a
		 JOIN storage_archivos f ON f.id=a.archivo_id
		 WHERE a.article_id=? AND f.estado='disponible'
		 ORDER BY a.posicion`, articleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := make([]ArticleFile, 0)
	for rows.Next() {
		var file ArticleFile
		var mime sql.NullString
		var size sql.NullInt64
		if err := rows.Scan(&file.ID, &file.Name, &mime, &size); err != nil {
			return nil, err
		}
		if mime.Valid {
			file.MIMEType = mime.String
		}
		if size.Valid {
			file.Size = &size.Int64
		}
		files = append(files, file)
	}
	return files, nil
}

func (r *Repository) Update(ctx context.Context, article *Article, attachmentIDs []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`UPDATE articles SET slug=?,title=?,subtitle=?,content=?,cover_file_id=?,status=?,published_at=? WHERE id=?`,
		article.Slug, article.Title, article.Subtitle, article.Content, article.CoverFileID, article.Status, article.PublishedAt, article.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM article_archivos WHERE article_id=?`, article.ID); err != nil {
		return err
	}
	for i, id := range attachmentIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO article_archivos (article_id,archivo_id,posicion) VALUES (?,?,?)`,
			article.ID, id, i); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM articles WHERE id=?`, id)
	return err
}

func (r *Repository) ValidateAvailableFiles(ctx context.Context, ids []string) error {
	unique := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" {
			unique[id] = true
		}
	}
	for id := range unique {
		var exists bool
		err := r.db.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM storage_archivos WHERE id=? AND estado='disponible')`, id).Scan(&exists)
		if err != nil {
			return err
		}
		if !exists {
			return errors.New("archivo inexistente o no disponible")
		}
	}
	return nil
}
