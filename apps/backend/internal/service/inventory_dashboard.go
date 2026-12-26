package service

import (
	"context"

	"github.com/harmansingh16/mrs/internal/model"
	"github.com/harmansingh16/mrs/internal/repository"
	"github.com/jackc/pgx/v5"
)

type OwnerChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type OwnerLayout struct {
	ID         string   `json:"id"`
	Version    int      `json:"version"`
	Categories []string `json:"categories"`
}

type OwnerScreen struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Layouts []OwnerLayout `json:"layouts"`
}

type OwnerCinema struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	City     string        `json:"city"`
	Timezone string        `json:"timezone"`
	Screens  []OwnerScreen `json:"screens"`
}

func (s *Inventory) ApprovedOwners(ctx context.Context, subject string, page repository.Page) (owners []OwnerChoice, err error) {
	err = s.admin(ctx, subject, func(tx pgx.Tx, _ model.Principal) error {
		rows, err := tx.Query(ctx, `SELECT id::text, display_name FROM users
WHERE 'OWNER'=ANY(roles) AND NOT suspended AND deleted_at IS NULL
ORDER BY display_name,id LIMIT $1 OFFSET $2`, page.Limit+1, page.Offset)
		if err != nil {
			return err
		}
		owners, err = pgx.CollectRows(rows, pgx.RowToStructByPos[OwnerChoice])
		return err
	})
	return owners, err
}

func (s *Inventory) OwnerCinemas(ctx context.Context, subject string) (cinemas []OwnerCinema, err error) {
	err = s.auth.change(ctx, subject, func(tx pgx.Tx, principal model.Principal) error {
		if !principal.Has(model.Owner) {
			return repository.Denied
		}
		rows, err := tx.Query(ctx, `SELECT c.id::text,c.name,c.city,c.timezone,
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',sc.id::text,'name',sc.name,'layouts',
   COALESCE((SELECT jsonb_agg(jsonb_build_object('id',l.id::text,'version',l.version,'categories',
     ARRAY(SELECT cat.name FROM seat_categories cat WHERE cat.layout_id=l.id ORDER BY cat.name))
     ORDER BY l.version DESC) FROM seat_layouts l WHERE l.screen_id=sc.id), '[]'::jsonb))
   ORDER BY sc.name,sc.id) FROM screens sc WHERE sc.cinema_id=c.id), '[]'::jsonb)
 FROM cinemas c WHERE c.owner_id=$1 ORDER BY c.name,c.id`, principal.ID)
		if err != nil {
			return err
		}
		cinemas, err = pgx.CollectRows(rows, pgx.RowToStructByPos[OwnerCinema])
		return err
	})
	return cinemas, err
}
