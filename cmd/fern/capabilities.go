package main

import (
	"io"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/check/constfold"
	"github.com/jakechampion/lang/internal/pkg/caps"
	"github.com/jakechampion/lang/internal/tools/gates"
)

func runCapabilities(srcPath, target string, w io.Writer) error {
	e, err := loadEntry(srcPath)
	if err != nil {
		return err
	}
	prog := e.prog
	if err := constfold.FoldWith(prog, gates.FoldInputs(target, nil)); err != nil {
		return e.format(err)
	}
	if _, err := checker.CheckTarget(prog, target); err != nil {
		return e.format(err)
	}
	constfold.PruneDeadArms(prog)
	rows, _ := gates.CapabilityRows(srcPath, prog)
	_, err = io.WriteString(w, caps.Format(rows))
	return err
}
