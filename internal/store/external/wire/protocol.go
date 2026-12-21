package wire

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

const (
	ProtocolVersion = 2
	JSONRPCVersion  = "2.0"
)

const (
	MethodInitialize = "initialize"
	MethodShutdown   = "shutdown"

	MethodListsCreate     = "lists.create"
	MethodListsGet        = "lists.get"
	MethodListsFindByName = "lists.find_by_name"
	MethodListsAll        = "lists.all"
	MethodListsSummaries  = "lists.summaries"
	MethodListsUpdate     = "lists.update"
	MethodListsDelete     = "lists.delete"
	MethodListsSweep      = "lists.sweep"

	MethodItemsGet     = "items.get"
	MethodItemsByLists = "items.by_lists"
	MethodItemsCreate  = "items.create"
	MethodItemsUpdate  = "items.update"
	MethodItemsDelete  = "items.delete"

	MethodStatusesCreate = "statuses.create"
	MethodStatusesGet    = "statuses.get"
	MethodStatusesAll    = "statuses.all"
	MethodStatusesDelete = "statuses.delete"

	MethodRetentionGet = "retention.get"
	MethodRetentionSet = "retention.set"

	MethodChangesSubscribe   = "changes.subscribe"
	MethodChangesEvent       = "changes.event"
	MethodChangesWatch       = "changes.watch"
	MethodChangesUnsubscribe = "changes.unsubscribe"

	MethodCancel = "$/cancel"
)

const (
	CodeParse          = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeNotInitialized = -32002
	CodeServer         = -32000
	CodeCancelled      = -32800
)

type Message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

func (m Message) IsRequest() bool { return m.Method != "" && len(m.ID) > 0 }

func (m Message) IsNotification() bool { return m.Method != "" && len(m.ID) == 0 }

func (m Message) IsResponse() bool { return m.Method == "" && len(m.ID) > 0 }

func NewRequest(id int64, method string, params any) (Message, error) {
	raw, err := marshalOptional(params)
	if err != nil {
		return Message{}, err
	}
	return Message{JSONRPC: JSONRPCVersion, ID: json.RawMessage(formatID(id)), Method: method, Params: raw}, nil
}

func NewNotification(method string, params any) (Message, error) {
	raw, err := marshalOptional(params)
	if err != nil {
		return Message{}, err
	}
	return Message{JSONRPC: JSONRPCVersion, Method: method, Params: raw}, nil
}

func NewResult(id json.RawMessage, result any) (Message, error) {
	raw, err := json.Marshal(result)
	if err != nil {
		return Message{}, err
	}
	return Message{JSONRPC: JSONRPCVersion, ID: id, Result: raw}, nil
}

func NewErrorResponse(id json.RawMessage, e *RPCError) Message {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return Message{JSONRPC: JSONRPCVersion, ID: id, Error: e}
}

func Encode(m Message) ([]byte, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func Decode(line []byte) (Message, error) {
	var m Message
	if err := json.Unmarshal(bytes.TrimSpace(line), &m); err != nil {
		return Message{}, err
	}
	if m.JSONRPC != JSONRPCVersion {
		return Message{}, fmt.Errorf("jsonrpc must be %q, got %q", JSONRPCVersion, m.JSONRPC)
	}
	return m, nil
}

func DecodeParams(raw json.RawMessage, into any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return &RPCError{Code: CodeInvalidParams, Message: "invalid params: " + err.Error()}
	}
	return nil
}

func marshalOptional(v any) (json.RawMessage, error) {
	if v == nil {
		return nil, nil
	}
	return json.Marshal(v)
}

func formatID(id int64) string { return strconv.FormatInt(id, 10) }
