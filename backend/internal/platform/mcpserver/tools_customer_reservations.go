package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"laguna-escondida/backend/internal/domain/dto"
)

// customerReservationLookback: a guest still sees yesterday's table as theirs.
const customerReservationLookback = 24 * time.Hour

// errReservationNotFound is the same for another guest's reservation and one that can no longer be
// cancelled, so the tool never reveals whether an id exists.
var errReservationNotFound = errors.New("reservation not found: it is not one of this customer's upcoming reservations")

type createMyReservationInput struct {
	Name      string  `json:"name" jsonschema:"the name the table is booked under"`
	PartySize int     `json:"party_size" jsonschema:"how many people, 1 to 50"`
	StartsAt  string  `json:"starts_at" jsonschema:"date and time with offset (RFC 3339), e.g. 2026-11-09T20:00:00-05:00"`
	Notes     *string `json:"notes,omitempty" jsonschema:"optional notes for the restaurant, e.g. a birthday or a high chair"`
}

type reservationIDInput struct {
	ReservationID string `json:"reservation_id" jsonschema:"the reservation id from create_my_reservation or get_my_reservations"`
}

type reservationView struct {
	ReservationID string                        `json:"reservation_id"`
	Name          string                        `json:"name"`
	PartySize     int                           `json:"party_size"`
	StartsAt      time.Time                     `json:"starts_at"`
	Status        dto.ReservationStatus         `json:"status"`
	PendingReason *dto.ReservationPendingReason `json:"pending_reason,omitempty"`
}

type myReservations struct {
	Reservations []reservationView `json:"reservations"`
}

// viewReservation drops pending_reason once staff have answered: it only explains a wait.
func viewReservation(r *dto.Reservation) reservationView {
	view := reservationView{ReservationID: r.ID, Name: r.Name, PartySize: r.PartySize, StartsAt: r.StartsAt, Status: r.Status}
	if r.Status == dto.ReservationStatusRequested {
		view.PendingReason = r.PendingReason
	}
	return view
}

func decodeReservation(body []byte) (*dto.Reservation, error) {
	var r dto.Reservation
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("decode reservation: %w", err)
	}
	return &r, nil
}

func registerCustomerReservationTools(s *mcp.Server, c *Client) {
	mcp.AddTool(s, &mcp.Tool{
		Name: "create_my_reservation",
		Description: "Book a table for the customer in this chat. Confirm the name, party size, date and time with the customer first. " +
			"Read the result's status before answering. If it is confirmed, the table is booked: tell the customer it is confirmed; " +
			"no further message will be sent about it. If it is requested, it is not confirmed yet: tell the customer that the " +
			"restaurant's staff will confirm it, and that they will be messaged once it is confirmed or declined. " +
			"pending_reason says why it waits for staff; it is for you, not a refusal.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in createMyReservationInput) (*mcp.CallToolResult, any, error) {
		who, err := customerIdentity(req)
		if err != nil {
			return toolError(err)
		}
		origin := customerOrigin(req)
		if origin == nil || origin.ChannelID == nil {
			return toolError(fmt.Errorf("the channel is missing: the channel did not send %s, so no confirmation could reach the customer; no reservation was created", channelIDHeader))
		}
		body, err := c.Post(ctx, "/api/reservations", dto.CreateReservationRequest{
			CustomerPhone:    who.Phone,
			CustomerIdentity: who.Identity,
			Name:             in.Name,
			PartySize:        in.PartySize,
			StartsAt:         in.StartsAt,
			Notes:            in.Notes,
			Source:           dto.ReservationSourceWhatsApp,
			Origin:           origin,
		})
		if err != nil {
			return backendFailure("the reservation was not created", err)
		}
		created, err := decodeReservation(body)
		if err != nil {
			return toolError(err)
		}
		return jsonOK(json.Marshal(viewReservation(created)))
	})

	mcp.AddTool(s, &mcp.Tool{
		Name: "get_my_reservations",
		Description: "List this customer's reservations from yesterday on, newest first, each with its status: " +
			"requested (waiting for staff), confirmed, declined, cancelled, visited or no_show.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
		who, err := customerIdentity(req)
		if err != nil {
			return toolError(err)
		}
		from := time.Now().Add(-customerReservationLookback).Format(time.RFC3339)
		params := query("phone", who.Phone, "from", from)
		if who.Phone == "" {
			if who.Identity == nil || who.Identity.Channel == "" || who.Identity.ID == "" {
				return toolError(errors.New("the customer identity is missing"))
			}
			params = query("identity_channel", who.Identity.Channel, "identity_id", who.Identity.ID, "from", from)
		}
		body, err := c.Get(ctx, "/api/reservations", params)
		if err != nil {
			return backendFailure("the reservations could not be loaded", err)
		}
		var list dto.ReservationListResponse
		if err := json.Unmarshal(body, &list); err != nil {
			return toolError(fmt.Errorf("decode reservations: %w", err))
		}
		views := make([]reservationView, 0, len(list.Reservations))
		for _, r := range list.Reservations {
			// Only the caller's, whatever the backend returned. Identities are not in the JSON, so
			// for one the backend's filter is the check.
			if r != nil && (who.Phone == "" || (r.ContactPhone != nil && *r.ContactPhone == who.Phone)) {
				views = append(views, viewReservation(r))
			}
		}
		sort.SliceStable(views, func(i, j int) bool { return views[i].StartsAt.After(views[j].StartsAt) })
		return jsonOK(json.Marshal(myReservations{Reservations: views}))
	})

	mcp.AddTool(s, &mcp.Tool{
		Name: "cancel_my_reservation",
		Description: "Cancel one of this customer's requested or confirmed reservations that has not started yet. " +
			"Fails with reservation not found for any other id; then only staff can help.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in reservationIDInput) (*mcp.CallToolResult, any, error) {
		who, err := customerIdentity(req)
		if err != nil {
			return toolError(err)
		}
		if _, parseErr := uuid.Parse(in.ReservationID); parseErr != nil {
			return toolError(errReservationNotFound)
		}
		cancel := dto.CancelReservationRequest{CustomerPhone: &who.Phone}
		if who.Phone == "" {
			cancel = dto.CancelReservationRequest{CustomerIdentity: who.Identity}
		}
		body, err := c.Post(ctx, "/api/reservations/"+url.PathEscape(in.ReservationID)+"/cancel", cancel)
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
			return toolError(errReservationNotFound)
		}
		if err != nil {
			return backendFailure("the reservation was not cancelled", err)
		}
		cancelled, err := decodeReservation(body)
		if err != nil {
			return toolError(err)
		}
		return jsonOK(json.Marshal(viewReservation(cancelled)))
	})

}
