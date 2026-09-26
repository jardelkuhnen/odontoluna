package rooms

import (
	"time"

	"github.com/google/uuid"
)

type createRequest struct {
	Name     string `json:"name" validate:"required,max=50"`
	Color    string `json:"color" validate:"required,hexcolor"`
	Position *int32 `json:"position" validate:"omitempty,gte=0,lte=1000"`
}

type updateRequest struct {
	Name     string `json:"name" validate:"required,max=50"`
	Color    string `json:"color" validate:"required,hexcolor"`
	Position *int32 `json:"position" validate:"required,gte=0,lte=1000"`
}

type roomResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Color     string    `json:"color"`
	Position  int32     `json:"position"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toResponse(r Room) roomResponse {
	return roomResponse{
		ID: r.ID, Name: r.Name, Color: r.Color, Position: r.Position,
		CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
	}
}

func toResponses(rs []Room) []roomResponse {
	out := make([]roomResponse, len(rs))
	for i, r := range rs {
		out[i] = toResponse(r)
	}
	return out
}
