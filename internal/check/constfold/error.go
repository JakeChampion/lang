package constfold

import (
	"fmt"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

type Error struct {
	Pos     ast.Position
	Msg     string
	Path    string
	ErrCode string
	// literal marks an error at a literal. Its message does not name the const.
	literal bool
}

func (e *Error) Error() string          { return fmt.Sprintf("fold error at %s: %s", e.Pos, e.Msg) }
func (e *Error) Position() ast.Position { return e.Pos }
func (e *Error) File() string           { return e.Path }
func (e *Error) SetFile(p string)       { e.Path = p }
func (e *Error) Code() string           { return e.ErrCode }
