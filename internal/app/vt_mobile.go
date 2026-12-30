//go:build (android && !amd64 && !arm64) || (ios && !arm64)

package app

import (
	"errors"
	"io"

	"github.com/egoist/mygo/ui"
)

type vtTerminal struct{}

func (*vtTerminal) Close() error     { return nil }
func (*vtTerminal) Feed([]byte)      {}
func (*vtTerminal) ClearScrollback() {}
func (*vtTerminal) ClearScreen()     {}
func (*vtTerminal) Text() string     { return "" }
func (*vtTerminal) Search(string)    {}
func (*vtTerminal) EndSearch()       {}
func (*vtTerminal) SearchNext()      {}
func (*vtTerminal) SearchPrevious()  {}

type vtTheme struct{}

type vtSearchStatus struct {
	Selected int
	Total    int
}

func vtLoad() error {
	return errors.ErrUnsupported
}

func vtView(_ *vtTerminal) ui.Element {
	return ui.Box()
}

func vtApplyAppearance(_ *vtTerminal, _, _ *vtTheme, _ string, _ float32) {}

func vtNewExecTerminal(_ io.ReadWriteCloser, _, _ *vtTheme, _ float32, _ func()) (*vtTerminal, error) {
	return nil, errors.ErrUnsupported
}

func vtNewLogTerminal(
	_ io.ReadWriteCloser,
	_, _ *vtTheme,
	_ int,
	_ float32,
	_ func(),
	_ func(ui.Modifiers, ui.Key) bool,
	_ func(vtSearchStatus),
) (*vtTerminal, error) {
	return nil, errors.ErrUnsupported
}

func buildTerminalTheme(_ string, _ *ui.Theme) *vtTheme {
	return nil
}
