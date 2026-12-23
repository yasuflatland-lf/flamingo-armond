package notionsync

import "backend/internal/usecase"

type syncResponse struct {
	CardgroupID string               `json:"cardgroupId"`
	Inserted    int64                `json:"inserted"`
	Updated     int64                `json:"updated"`
	Deleted     int64                `json:"deleted"`
	Parsed      []parsedRowResponse  `json:"parsed"`
	ParseErrors []parseErrorResponse `json:"parseErrors"`
	KeptPages   []keptPageResponse   `json:"keptPages"`
}

type keptPageResponse struct {
	PageID string `json:"pageId"`
	Reason string `json:"reason"`
}

type parsedRowResponse struct {
	Front        string `json:"front"`
	Back         string `json:"back"`
	SourcePageID string `json:"sourcePageId"`
	Line         int    `json:"line"`
}

type parseErrorResponse struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
	Kind    string `json:"kind"`
	Snippet string `json:"snippet,omitempty"`
	Front   string `json:"front,omitempty"`
	Back    string `json:"back,omitempty"`
}

func toSyncResponse(out usecase.MasterNotionSyncOutput) syncResponse {
	resp := syncResponse{
		CardgroupID: out.CardgroupID,
		Inserted:    out.Inserted,
		Updated:     out.Updated,
		Deleted:     out.Deleted,
	}
	if out.Parsed != nil {
		resp.Parsed = make([]parsedRowResponse, len(out.Parsed))
		for i, row := range out.Parsed {
			resp.Parsed[i] = parsedRowResponse{
				Front: row.Front, Back: row.Back, SourcePageID: row.SourcePageID, Line: row.Line,
			}
		}
	}
	if out.ParseErrors != nil {
		resp.ParseErrors = make([]parseErrorResponse, len(out.ParseErrors))
		for i, e := range out.ParseErrors {
			resp.ParseErrors[i] = parseErrorResponse{
				Line: e.Line, Message: e.Message, Kind: string(e.Kind),
				Snippet: e.Snippet, Front: e.Front, Back: e.Back,
			}
		}
	}
	if out.KeptPages != nil {
		resp.KeptPages = make([]keptPageResponse, len(out.KeptPages))
		for i, page := range out.KeptPages {
			resp.KeptPages[i] = keptPageResponse{PageID: page.PageID, Reason: string(page.Reason)}
		}
	}
	return resp
}
