package soroban

import (
	"context"
	"fmt"
	"math"
	"time"
)

// Event represents a Stellar RPC event. Topics and Data contain base64 XDR.
type Event struct {
	ContractAddress string   `json:"contractAddress"`
	Topics          []string `json:"topics"`
	Data            string   `json:"data"`
	Ledger          uint32   `json:"ledger"`
	// LedgerCloseTime is the Unix timestamp of the ledger close.
	LedgerCloseTime uint64 `json:"ledgerCloseTime"`
	ID              string `json:"id"`
	// PagingToken is populated by RPC providers that include per-event tokens.
	PagingToken     string `json:"pagingToken,omitempty"`
	Type            string `json:"type,omitempty"`
	TransactionHash string `json:"txHash,omitempty"`
}

// GetEventsRequest defines the parameters for getEvents.
type GetEventsRequest struct {
	Cursor string `json:"cursor,omitempty"`
	Limit  int32  `json:"limit,omitempty"`
	// Order may be empty or "asc". Stellar RPC paginates forward only.
	Order   string        `json:"order,omitempty"`
	Filters *EventFilters `json:"filters,omitempty"`
}

// EventFilters defines matching criteria and optional inclusive ledger bounds.
type EventFilters struct {
	ContractIDs []string `json:"contractIds,omitempty"`
	Types       []string `json:"types,omitempty"`
	// Topics holds patterns in Stellar RPC format, including base64 XDR and wildcards.
	Topics      [][]string `json:"topics,omitempty"`
	StartLedger uint32     `json:"startLedger,omitempty"`
	StopLedger  uint32     `json:"stopLedger,omitempty"`
	// Deprecated: Stellar RPC does not support filtering by transaction hash.
	TransactionID string        `json:"txId,omitempty"`
	LedgerBounds  *LedgerBounds `json:"ledgerBounds,omitempty"`
}

// LedgerBounds specifies an inclusive range of ledgers.
type LedgerBounds struct {
	MinLedger uint32 `json:"minLedger,omitempty"`
	MaxLedger uint32 `json:"maxLedger,omitempty"`
}

// GetEventsResponse contains a page of events and the cursor for the next page.
type GetEventsResponse struct {
	LatestLedger uint32  `json:"latestLedger"`
	OldestLedger uint32  `json:"oldestLedger,omitempty"`
	Events       []Event `json:"events"`
	Cursor       string  `json:"cursor,omitempty"`
}

type rpcEventQuery struct {
	StartLedger uint32              `json:"startLedger,omitempty"`
	EndLedger   uint32              `json:"endLedger,omitempty"`
	Filters     []rpcEventFilter    `json:"filters,omitempty"`
	Pagination  *rpcEventPagination `json:"pagination,omitempty"`
}

type rpcEventFilter struct {
	Type        string     `json:"type,omitempty"`
	ContractIDs []string   `json:"contractIds,omitempty"`
	Topics      [][]string `json:"topics,omitempty"`
}

type rpcEventPagination struct {
	Cursor string `json:"cursor,omitempty"`
	Limit  int32  `json:"limit,omitempty"`
}

type rpcEvent struct {
	Event
	ContractID     string    `json:"contractId"`
	Topic          []string  `json:"topic"`
	Value          string    `json:"value"`
	LedgerClosedAt time.Time `json:"ledgerClosedAt"`
}

func (row rpcEvent) event() Event {
	event := row.Event
	if row.ContractID != "" {
		event.ContractAddress = row.ContractID
	}
	if row.Topic != nil {
		event.Topics = row.Topic
	}
	if row.Value != "" {
		event.Data = row.Value
	}
	if !row.LedgerClosedAt.IsZero() && row.LedgerClosedAt.Unix() >= 0 {
		event.LedgerCloseTime = uint64(row.LedgerClosedAt.Unix())
	}
	return event
}

// GetEvents returns events matching the filters and pagination options. Without
// explicit bounds or a cursor, it starts at the endpoint's latest ledger.
func (c *Client) GetEvents(ctx context.Context, req *GetEventsRequest) (*GetEventsResponse, error) {
	query, err := buildEventQuery(req)
	if err != nil {
		return nil, err
	}
	if query.StartLedger == 0 && (query.Pagination == nil || query.Pagination.Cursor == "") {
		latest, err := c.GetLatestLedger(ctx)
		if err != nil {
			return nil, err
		}
		query.StartLedger = latest.Sequence
	}

	var response struct {
		LatestLedger uint32     `json:"latestLedger"`
		OldestLedger uint32     `json:"oldestLedger"`
		Events       []rpcEvent `json:"events"`
		Cursor       string     `json:"cursor"`
	}
	if err := c.call(ctx, "getEvents", query, &response); err != nil {
		return nil, err
	}

	events := make([]Event, 0, len(response.Events))
	for _, row := range response.Events {
		events = append(events, row.event())
	}
	return &GetEventsResponse{
		LatestLedger: response.LatestLedger,
		OldestLedger: response.OldestLedger,
		Events:       events,
		Cursor:       response.Cursor,
	}, nil
}

func buildEventQuery(req *GetEventsRequest) (rpcEventQuery, error) {
	var query rpcEventQuery
	if req == nil {
		return query, nil
	}
	if req.Order != "" && req.Order != "asc" {
		return query, fmt.Errorf("soroban: getEvents only supports ascending order")
	}
	if req.Limit < 0 || req.Limit > 10000 {
		return query, fmt.Errorf("soroban: getEvents limit must be between 1 and 10000, or 0 for the server default")
	}
	if req.Cursor != "" || req.Limit > 0 {
		query.Pagination = &rpcEventPagination{Cursor: req.Cursor, Limit: req.Limit}
	}
	if req.Filters == nil {
		return query, nil
	}
	filters := req.Filters
	if filters.TransactionID != "" {
		return query, fmt.Errorf("soroban: getEvents does not support filtering by transaction hash")
	}
	start, stop := filters.StartLedger, filters.StopLedger
	if filters.LedgerBounds != nil {
		if start == 0 {
			start = filters.LedgerBounds.MinLedger
		}
		if stop == 0 {
			stop = filters.LedgerBounds.MaxLedger
		}
	}
	if (start != 0 || stop != 0) && req.Cursor != "" {
		return query, fmt.Errorf("soroban: getEvents ledger bounds and a cursor cannot be used together")
	}
	query.StartLedger = start
	if stop != 0 {
		if start == 0 || stop < start || stop == math.MaxUint32 {
			return query, fmt.Errorf("soroban: getEvents stop ledger requires a start ledger and a valid inclusive range")
		}
		query.EndLedger = stop + 1
	}
	for _, eventType := range filters.Types {
		query.Filters = append(query.Filters, rpcEventFilter{
			Type: eventType, ContractIDs: filters.ContractIDs, Topics: filters.Topics,
		})
	}
	if len(query.Filters) == 0 && (len(filters.ContractIDs) > 0 || len(filters.Topics) > 0) {
		query.Filters = []rpcEventFilter{{ContractIDs: filters.ContractIDs, Topics: filters.Topics}}
	}
	return query, nil
}
