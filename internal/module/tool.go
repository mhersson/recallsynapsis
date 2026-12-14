package module

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mhersson/recallsynapsis/internal/store"
)

// Tool is one MCP tool of a module. NewTool makes one. Only an API token
// reaches a tool, so a module tool asks for read or write, and one that asks
// for neither stops the start.
type Tool struct {
	Name        string
	Description string
	Access      Access
	asked       bool
	add         func(*mcp.Server, *mcp.Tool, Guard)
}

// Guard runs one call of a tool that asks for access: it may refuse the
// call, give run the context to run in, and change the error run returns.
type Guard func(ctx context.Context, req *mcp.CallToolRequest, access Access, run func(context.Context) error) error

// NewTool returns the tool that do serves, whose input and output schemas
// are inferred from In and Out, so a module never touches the SDK.
func NewTool[In, Out any](name, description string, access Access, do func(context.Context, In) (Out, error)) Tool {
	return Tool{Name: name, Description: description, Access: access, add: func(srv *mcp.Server, tool *mcp.Tool, guard Guard) {
		tool.InputSchema = inputSchema[In]()
		mcp.AddTool(srv, tool,
			func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
				var out Out

				err := guard(ctx, req, access, func(ctx context.Context) (err error) {
					out, err = do(ctx, in)

					return err
				})

				return nil, out, err
			})
	}}
}

// inputSchema is the schema the SDK would infer from In, with "null" dropped
// from every type list: Gemini refuses a list such as ["null", "array"], and
// with it the whole request. A field left out still means it was not given.
func inputSchema[In any]() *jsonschema.Schema {
	schema, err := jsonschema.ForType(reflect.TypeFor[In](), &jsonschema.ForOptions{})
	if err != nil {
		panic(err)
	}

	dropNull(schema)

	return schema
}

func dropNull(s *jsonschema.Schema) {
	if s == nil {
		return
	}

	s.Types = slices.DeleteFunc(s.Types, func(t string) bool { return t == "null" })
	if len(s.Types) == 1 {
		s.Type, s.Types = s.Types[0], nil
	}

	for _, p := range s.Properties {
		dropNull(p)
	}

	dropNull(s.Items)
	dropNull(s.AdditionalProperties)
}

// Asked returns t as a tool Claude Code asks its user about before every call.
func (t Tool) Asked() Tool {
	t.asked = true

	return t
}

// AddTo adds t to srv, with each of its calls run by guard.
func (t Tool) AddTo(srv *mcp.Server, guard Guard) {
	tool := &mcp.Tool{Name: t.Name, Description: t.Description}
	if t.asked {
		// Claude Code prompts for every call of a tool that carries it, in auto
		// mode too, and refuses the call where nobody is there to answer.
		tool.Meta = mcp.Meta{"anthropic/requiresUserInteraction": true}
	}

	t.add(srv, tool, guard)
}

// Capped refuses a text given to a tool as field when it is longer than
// limit, which counts characters, not bytes. A nil text was not given.
func Capped(field string, text *string, limit int) error {
	if text == nil {
		return nil
	}

	if count := utf8.RuneCountInString(*text); count > limit {
		return fmt.Errorf("%s is %d characters, over the cap of %d on a text a tool keeps: %w", field, count, limit, store.ErrInvalid)
	}

	return nil
}
