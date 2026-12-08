package main

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/Northbound-Dev/soroban-go-toolkit/pkg/soroban"
)

// eventsOutput is the CLI's own JSON shape for events read.
//
// The client returns types that would serialise into something verbose
// and tied to the SDK's internal representation. Declaring the output
// explicitly keeps --json a stable contract for scripts.
type eventsOutput struct {
	LatestLedger uint32        `json:"latestLedger"`
	Events       []eventOutput `json:"events"`
	Cursor       string        `json:"cursor,omitempty"`
}

// eventOutput is the CLI's own JSON shape for a single event.
type eventOutput struct {
	ContractAddress string   `json:"contractAddress"`
	Topics          []string `json:"topics"`
	Data            string   `json:"data"`
	Ledger          uint32   `json:"ledger"`
	LedgerCloseTime uint64   `json:"ledgerCloseTime"`
	ID              string   `json:"id"`
	PagingToken     string   `json:"pagingToken,omitempty"`
	Type            string   `json:"type,omitempty"`
	TransactionHash string   `json:"txHash,omitempty"`
}

func newEventsOutput(resp *soroban.GetEventsResponse) eventsOutput {
	eventOutputs := make([]eventOutput, len(resp.Events))
	for i, event := range resp.Events {
		eventOutputs[i] = eventOutput{
			ContractAddress: event.ContractAddress,
			Topics:          event.Topics,
			Data:            event.Data,
			Ledger:          event.Ledger,
			LedgerCloseTime: event.LedgerCloseTime,
			ID:              event.ID,
			PagingToken:     event.PagingToken,
			Type:            event.Type,
			TransactionHash: event.TransactionHash,
		}
	}

	return eventsOutput{
		LatestLedger: resp.LatestLedger,
		Events:       eventOutputs,
		Cursor:       resp.Cursor,
	}
}

func printEvents(w io.Writer, out eventsOutput) {
	_, _ = fmt.Fprintf(w, "latest ledger: %d\n", out.LatestLedger)
	_, _ = fmt.Fprintf(w, "found:         %d events\n", len(out.Events))
	if out.Cursor != "" {
		_, _ = fmt.Fprintf(w, "cursor:        %s\n", out.Cursor)
	}
	_, _ = fmt.Fprintln(w)

	for i, event := range out.Events {
		if i > 0 {
			_, _ = fmt.Fprintln(w)
		}
		_, _ = fmt.Fprintf(w, "event %d:\n", i+1)
		_, _ = fmt.Fprintf(w, "  contract:    %s\n", event.ContractAddress)
		_, _ = fmt.Fprintf(w, "  topics:      %q\n", event.Topics)
		_, _ = fmt.Fprintf(w, "  data:        %s\n", event.Data)
		_, _ = fmt.Fprintf(w, "  ledger:      %d\n", event.Ledger)
		_, _ = fmt.Fprintf(w, "  ledger time: %d\n", event.LedgerCloseTime)
		_, _ = fmt.Fprintf(w, "  id:          %s\n", event.ID)
		if event.Type != "" {
			_, _ = fmt.Fprintf(w, "  type:        %s\n", event.Type)
		}
		if event.TransactionHash != "" {
			_, _ = fmt.Fprintf(w, "  tx hash:     %s\n", event.TransactionHash)
		}
		if event.PagingToken != "" {
			_, _ = fmt.Fprintf(w, "  paging tok:  %s\n", event.PagingToken)
		}
	}
}

// newEventsCommand creates the sorobango events command.
func newEventsCommand(opts *options) *cobra.Command {
	var (
		cursor        string
		limit         int32
		order         string
		contractIDs   stringsliceValue
		eventTypes    stringsliceValue
		startLedger   uint32
		stopLedger    uint32
		transactionID string
	)

	cmd := &cobra.Command{
		Use:   "events",
		Short: "Query Soroban contract events",
		Long: `Query contract events emitted on the Stellar Soroban network.

Events can be filtered by contract address, event type, ledger range, and
pagination options. This is useful for building indexers, monitoring dApp
activity, or analyzing contract behavior over time.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if transactionID != "" {
				return fmt.Errorf("filtering events by transaction hash is unsupported by Stellar RPC")
			}
			client, err := opts.client()
			if err != nil {
				return err
			}

			var filters *soroban.EventFilters
			if len(contractIDs) > 0 || len(eventTypes) > 0 || startLedger > 0 || stopLedger > 0 {
				filters = &soroban.EventFilters{
					ContractIDs: contractIDs,
					Types:       eventTypes,
					StartLedger: startLedger,
					StopLedger:  stopLedger,
				}
			}

			req := &soroban.GetEventsRequest{
				Cursor:  cursor,
				Limit:   limit,
				Order:   order,
				Filters: filters,
			}

			resp, err := client.GetEvents(cmd.Context(), req)
			if err != nil {
				return err
			}

			out := newEventsOutput(resp)
			return emit(cmd, opts.asJSON, out, func(w io.Writer) {
				printEvents(w, out)
			})
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&cursor, "cursor", "", "pagination cursor (from previous response)")
	flags.Int32Var(&limit, "limit", 0, "maximum number of events to return (0 = server default)")
	flags.StringVar(&order, "order", "", "event order (asc only)")
	flags.Var(&contractIDs, "contract-id", "contract address to filter by (can be repeated)")
	flags.Var(&eventTypes, "type", "event type to filter by (can be repeated)")
	flags.Uint32Var(&startLedger, "start-ledger", 0, "minimum ledger (inclusive) to consider")
	flags.Uint32Var(&stopLedger, "stop-ledger", 0, "maximum ledger (inclusive) to consider")
	flags.StringVar(&transactionID, "transaction-id", "", "transaction hash (unsupported by Stellar RPC)")

	return cmd
}

// stringsliceValue is a cobra.Value that accumulates string values into a slice.
type stringsliceValue []string

func (s *stringsliceValue) Set(val string) error {
	*s = append(*s, val)
	return nil
}

func (s *stringsliceValue) String() string {
	return fmt.Sprintf("%v", *s)
}

func (s *stringsliceValue) Type() string {
	return "string"
}
