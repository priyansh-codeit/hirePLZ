package api

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/storage"
)

func (s *server) mcp(c *fiber.Ctx) error {
	var request struct {
		Version string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	rpcError := func(code int, message string) error {
		var id any
		if len(request.ID) > 0 {
			id = request.ID
		}
		return c.JSON(fiber.Map{"jsonrpc": "2.0", "id": id, "error": fiber.Map{"code": code, "message": message}})
	}
	if json.Unmarshal(c.Body(), &request) != nil || request.Version != "2.0" || request.Method == "" {
		return rpcError(-32600, "Invalid JSON-RPC request")
	}
	if len(request.ID) == 0 {
		return c.SendStatus(202)
	}
	result := func(value any) error { return c.JSON(fiber.Map{"jsonrpc": "2.0", "id": request.ID, "result": value}) }
	shape := func(properties fiber.Map, required ...string) fiber.Map {
		schema := fiber.Map{"type": "object", "properties": properties}
		if len(required) > 0 {
			schema["required"] = required
		}
		return schema
	}
	text := fiber.Map{"type": "string"}
	switch request.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(request.Params, &params)
		protocol := "2025-06-18"
		if params.ProtocolVersion == "2025-03-26" || params.ProtocolVersion == "2025-11-25" {
			protocol = params.ProtocolVersion
		}
		return result(fiber.Map{"protocolVersion": protocol, "capabilities": fiber.Map{"tools": fiber.Map{}}, "serverInfo": fiber.Map{"name": "hireplz", "version": "0.1.0"}})
	case "ping":
		return result(fiber.Map{})
	case "tools/list":
		return result(fiber.Map{"tools": []fiber.Map{
			{"name": "search_jobs", "description": "Search active tech jobs. Defaults to India.", "inputSchema": shape(fiber.Map{"q": text, "country": text, "location": text, "mode": text, "level": text, "limit": fiber.Map{"type": "integer", "minimum": 1, "maximum": 25}}), "annotations": fiber.Map{"readOnlyHint": true}},
			{"name": "get_job", "description": "Get a posting by its public ID.", "inputSchema": shape(fiber.Map{"id": text}, "id"), "annotations": fiber.Map{"readOnlyHint": true}},
		}})
	case "tools/call":
		var call struct {
			Name      string `json:"name"`
			Arguments struct {
				catalog.Filters
				ID    string `json:"id"`
				Limit int    `json:"limit"`
			} `json:"arguments"`
		}
		if json.Unmarshal(request.Params, &call) != nil {
			return rpcError(-32602, "Invalid tool arguments")
		}
		var payload any
		switch call.Name {
		case "search_jobs":
			if call.Arguments.Country == "" {
				call.Arguments.Country = "India"
			}
			limit := call.Arguments.Limit
			if limit == 0 {
				limit = 10
			}
			jobs, err := s.store.Jobs(c.UserContext())
			if err != nil {
				return rpcError(-32603, "The catalogue is unavailable")
			}
			jobs = catalog.Filter(jobs, catalog.Parse(call.Arguments.Filters), time.Now())
			payload = fiber.Map{"jobs": jobs[:min(len(jobs), max(1, min(25, limit)))], "total": len(jobs)}
		case "get_job":
			job, err := s.store.Job(c.UserContext(), call.Arguments.ID)
			if errors.Is(err, storage.ErrMissing) {
				return result(fiber.Map{"content": []fiber.Map{{"type": "text", "text": "This posting is unavailable."}}, "isError": true})
			}
			if err != nil {
				return rpcError(-32603, "The catalogue is unavailable")
			}
			payload = job
		default:
			return rpcError(-32602, "Unknown tool")
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return rpcError(-32603, "Cannot encode result")
		}
		return result(fiber.Map{"content": []fiber.Map{{"type": "text", "text": string(raw)}}})
	default:
		return rpcError(-32601, "Unknown method")
	}
}
