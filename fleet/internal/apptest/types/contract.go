package types

import "github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"

// The Control API and relays exchange a test as a contracts.DeploymentTest;
// these two functions are the only place the two shapes meet.

// FromContract reads a test as fleet control and relays exchange it. It does
// not check it; Normalize does.
func FromContract(t contracts.DeploymentTest) Test {
	out := Test{Method: t.Method, Path: t.Path, BodyKind: t.BodyKind, Body: t.Body, ExpectStatus: int(t.ExpectStatus),
		ExpectContentType: t.ExpectContentType, ExpectContains: t.ExpectContains, ExpectMinBytes: t.ExpectMinBytes,
		TimeoutMs:    int(t.TimeoutMs),
		ExpectStream: StreamCheck{MinEvents: int(t.ExpectStream.MinEvents), LastContains: t.ExpectStream.LastContains}}
	for _, h := range t.Headers {
		out.Headers = append(out.Headers, Header{Name: h.Name, Value: h.Value})
	}
	for _, c := range t.ExpectJSON {
		out.ExpectJSON = append(out.ExpectJSON, ValueCheck{Path: c.Path, Is: c.Is, Value: c.Value})
	}
	for _, p := range t.Parts {
		out.Parts = append(out.Parts, Part{Name: p.Name, Value: p.Value, File: p.File})
	}
	return out
}

// Contract is the test as fleet control and relays exchange it.
func (t Test) Contract() contracts.DeploymentTest {
	out := contracts.DeploymentTest{Method: t.Method, Path: t.Path, Headers: make([]contracts.TestHeader, 0, len(t.Headers)),
		BodyKind: t.BodyKind, Body: t.Body, ExpectStatus: int64(t.ExpectStatus), ExpectContentType: t.ExpectContentType,
		Parts:          make([]contracts.TestPart, 0, len(t.Parts)),
		ExpectContains: append([]string{}, t.ExpectContains...), ExpectJSON: make([]contracts.ValueCheck, 0, len(t.ExpectJSON)),
		ExpectMinBytes: t.ExpectMinBytes, TimeoutMs: int64(t.TimeoutMs),
		ExpectStream: contracts.StreamCheck{MinEvents: int64(t.ExpectStream.MinEvents), LastContains: t.ExpectStream.LastContains}}
	for _, h := range t.Headers {
		out.Headers = append(out.Headers, contracts.TestHeader{Name: h.Name, Value: h.Value})
	}
	for _, c := range t.ExpectJSON {
		out.ExpectJSON = append(out.ExpectJSON, contracts.ValueCheck{Path: c.Path, Is: c.Is, Value: c.Value})
	}
	for _, p := range t.Parts {
		out.Parts = append(out.Parts, contracts.TestPart{Name: p.Name, Value: p.Value, File: p.File})
	}
	return out
}
