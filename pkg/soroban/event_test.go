package soroban

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"sync"
	"testing"
)

func TestGetEvents(t *testing.T) {
	const contract = "CDLZFC3SYJYDZT7K67VZ75HPJVIEUVNIXF47ZG2FB2RMQQVU2HHGCYSC"
	const result = `{"latestLedger":200,"oldestLedger":100,"events":[{"type":"contract","ledger":151,"ledgerClosedAt":"2021-01-01T00:00:00Z","contractId":"` + contract + `","id":"event1","topic":["AAAAAQ=="],"value":"AAAAAg==","txHash":"hash1"}],"cursor":"next"}`
	tests := []struct {
		name       string
		req        *GetEventsRequest
		wantParams string
	}{
		{
			name: "indexed range and filter",
			req: &GetEventsRequest{Limit: 2, Filters: &EventFilters{
				StartLedger: 150, StopLedger: 151, ContractIDs: []string{contract},
				Types: []string{"contract"}, Topics: [][]string{{"AAAAAQ==", "**"}},
			}},
			wantParams: `{"startLedger":150,"endLedger":152,"filters":[{"type":"contract","contractIds":["` + contract + `"],"topics":[["AAAAAQ==","**"]]}],"pagination":{"limit":2}}`,
		},
		{
			name:       "resume from cursor",
			req:        &GetEventsRequest{Cursor: "previous", Limit: 10, Order: "asc"},
			wantParams: `{"pagination":{"cursor":"previous","limit":10}}`,
		},
		{
			name:       "default starts from latest ledger",
			wantParams: `{"startLedger":200}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var captured capturedRequest
			var mu sync.Mutex
			events := serveResult(t, result, &captured)
			var ledger capturedRequest
			latest := serveResult(t, `{"sequence":200}`, &ledger)
			client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				if tt.req == nil && ledger.Method == "" {
					latest(w, r)
					return
				}
				events(w, r)
			})
			got, err := client.GetEvents(context.Background(), tt.req)
			if err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if tt.req == nil && ledger.Method != "getLatestLedger" {
				t.Fatalf("default ledger method = %q", ledger.Method)
			}
			if captured.Method != "getEvents" {
				t.Fatalf("method = %q, want getEvents", captured.Method)
			}
			var gotParams, wantParams any
			if err := json.Unmarshal(captured.Params, &gotParams); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tt.wantParams), &wantParams); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotParams, wantParams) {
				t.Errorf("params = %s, want %s", captured.Params, tt.wantParams)
			}

			want := &GetEventsResponse{
				LatestLedger: 200, OldestLedger: 100, Cursor: "next",
				Events: []Event{{
					ContractAddress: contract, Topics: []string{"AAAAAQ=="}, Data: "AAAAAg==",
					Ledger: 151, LedgerCloseTime: 1609459200, ID: "event1", Type: "contract", TransactionHash: "hash1",
				}},
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("response = %+v, want %+v", got, want)
			}
		})
	}
}

func TestGetEventsRejectsUnsupportedQueries(t *testing.T) {
	for _, req := range []GetEventsRequest{
		{Order: "desc"},
		{Limit: -1},
		{Cursor: "previous", Filters: &EventFilters{StartLedger: 150}},
		{Filters: &EventFilters{StartLedger: 150, StopLedger: 149}},
		{Filters: &EventFilters{TransactionID: "hash1"}},
	} {
		if _, err := buildEventQuery(&req); err == nil {
			t.Errorf("buildEventQuery(%+v) succeeded", req)
		}
	}
}
