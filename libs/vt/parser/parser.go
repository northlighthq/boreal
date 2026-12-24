package parser

import "unicode/utf8"

const (
	maxParams        = 32
	maxIntermediates = 4
	maxOSCLen        = 64 * 1024
	maxParamValue    = 65535
)

type parserState uint8

const (
	stateGround parserState = iota
	stateEscape
	stateEscapeIntermediate
	stateCSIEntry
	stateCSIParam
	stateCSIIntermediate
	stateCSIIgnore
	stateOSC
	stateStringIgnore
)

type Handler interface {
	Print(letter rune)
	Execute(value byte)
	CSI(params *Params, intermediates []byte, final byte)
	ESC(intermediates []byte, final byte)
	OSC(data []byte)
}

type ASCIIPrinter interface {
	PrintASCII(secret []byte)
}

type Params struct {
	vals  [maxParams]int
	sub   [maxParams]bool
	count int
}

func (params *Params) Len() int {
	return params.count
}

func (params *Params) Get(index, def int) int {
	if index >= params.count || params.vals[index] == 0 {
		return def
	}

	return params.vals[index]
}

func (params *Params) Raw(index int) int {
	if index >= params.count {
		return 0
	}

	return params.vals[index]
}

func (params *Params) IsSub(index int) bool {
	return index < params.count && params.sub[index]
}

func (params *Params) reset() {
	params.count = 0
}

type Parser struct {
	handler Handler
	ascii   ASCIIPrinter
	state   parserState

	params   Params
	hasDigit bool
	nextSub  bool
	inter    [maxIntermediates]byte
	interLen int
	osc      []byte
	utf8Buf  [utf8.UTFMax]byte
	utf8Len  int
	utf8Need int
}

func New(handler Handler) *Parser {
	ps := &Parser{handler: handler}
	ps.ascii, _ = handler.(ASCIIPrinter)
	return ps
}

func (ps *Parser) Feed(data []byte) {
	for index := 0; index < len(data); index++ {
		value := data[index]

		if ps.state != stateGround || ps.utf8Need != 0 || value < 0x20 || value >= 0x7f {
			ps.step(value)
			continue
		}

		if ps.ascii == nil {
			ps.handler.Print(rune(value))
			continue
		}

		end := index + 1

		for end < len(data) && data[end] >= 0x20 && data[end] < 0x7f {
			end++
		}

		ps.ascii.PrintASCII(data[index:end])
		index = end - 1
	}
}

func (ps *Parser) step(value byte) {
	switch value {
	case 0x18, 0x1a:
		ps.abortUTF8()
		ps.handler.Execute(value)
		ps.state = stateGround
		return
	case 0x1b:
		ps.abortUTF8()

		if ps.state == stateOSC {
			ps.handler.OSC(ps.osc)
		}

		ps.clear()
		ps.state = stateEscape
		return
	}

	switch ps.state {
	case stateGround:
		ps.ground(value)
	case stateEscape:
		ps.escape(value)
	case stateEscapeIntermediate:
		ps.escapeIntermediate(value)
	case stateCSIEntry, stateCSIParam:
		ps.csiParam(value)
	case stateCSIIntermediate:
		ps.csiIntermediate(value)
	case stateCSIIgnore:
		ps.csiIgnore(value)
	case stateOSC:
		ps.oscString(value)
	case stateStringIgnore:
	}
}

func (ps *Parser) ground(value byte) {
	if value < 0x20 {
		ps.abortUTF8()
		ps.handler.Execute(value)
		return
	}

	if value == 0x7f {
		return
	}

	if value < 0x80 {
		ps.abortUTF8()
		ps.handler.Print(rune(value))
		return
	}

	ps.feedUTF8(value)
}

func (ps *Parser) feedUTF8(value byte) {
	if ps.utf8Need == 0 {
		switch {
		case value&0xe0 == 0xc0:
			ps.utf8Need = 2
		case value&0xf0 == 0xe0:
			ps.utf8Need = 3
		case value&0xf8 == 0xf0:
			ps.utf8Need = 4
		default:
			ps.handler.Print(utf8.RuneError)
			return
		}

		ps.utf8Buf[0] = value
		ps.utf8Len = 1
		return
	}

	if value&0xc0 != 0x80 {
		ps.abortUTF8()
		ps.ground(value)
		return
	}

	ps.utf8Buf[ps.utf8Len] = value
	ps.utf8Len++

	if ps.utf8Len < ps.utf8Need {
		return
	}

	letter, _ := utf8.DecodeRune(ps.utf8Buf[:ps.utf8Len])
	ps.utf8Len, ps.utf8Need = 0, 0
	ps.handler.Print(letter)
}

func (ps *Parser) abortUTF8() {
	if ps.utf8Need == 0 {
		return
	}

	ps.utf8Len, ps.utf8Need = 0, 0
	ps.handler.Print(utf8.RuneError)
}

func (ps *Parser) escape(value byte) {
	switch {
	case value < 0x20:
		ps.handler.Execute(value)
	case value <= 0x2f:
		ps.collect(value)
		ps.state = stateEscapeIntermediate
	case value == '[':
		ps.state = stateCSIEntry
	case value == ']':
		ps.osc = ps.osc[:0]
		ps.state = stateOSC
	case value == 'P', value == 'X', value == '^', value == '_':
		ps.state = stateStringIgnore
	case value < 0x7f:
		ps.handler.ESC(ps.inter[:ps.interLen], value)
		ps.state = stateGround
	}
}

func (ps *Parser) escapeIntermediate(value byte) {
	switch {
	case value < 0x20:
		ps.handler.Execute(value)
	case value <= 0x2f:
		ps.collect(value)
	case value < 0x7f:
		ps.handler.ESC(ps.inter[:ps.interLen], value)
		ps.state = stateGround
	}
}

func (ps *Parser) csiParam(value byte) {
	switch {
	case value < 0x20:
		ps.handler.Execute(value)
	case value >= '0' && value <= '9':
		ps.digit(value)
		ps.state = stateCSIParam
	case value == ';' || value == ':':
		ps.separator(value == ':')
		ps.state = stateCSIParam
	case value >= 0x3c && value <= 0x3f:
		if ps.state != stateCSIEntry {
			ps.state = stateCSIIgnore
			return
		}

		ps.collect(value)
		ps.state = stateCSIParam
	case value <= 0x2f:
		ps.collect(value)
		ps.state = stateCSIIntermediate
	case value >= 0x40 && value < 0x7f:
		ps.dispatchCSI(value)
	}
}

func (ps *Parser) csiIntermediate(value byte) {
	switch {
	case value < 0x20:
		ps.handler.Execute(value)
	case value <= 0x2f:
		ps.collect(value)
	case value <= 0x3f:
		ps.state = stateCSIIgnore
	case value < 0x7f:
		ps.dispatchCSI(value)
	}
}

func (ps *Parser) csiIgnore(value byte) {
	switch {
	case value < 0x20:
		ps.handler.Execute(value)
	case value >= 0x40 && value < 0x7f:
		ps.state = stateGround
	}
}

func (ps *Parser) oscString(value byte) {
	if value == 0x07 {
		ps.handler.OSC(ps.osc)
		ps.state = stateGround
		return
	}

	if value < 0x20 || len(ps.osc) >= maxOSCLen {
		return
	}

	ps.osc = append(ps.osc, value)
}

func (ps *Parser) digit(value byte) {
	params := &ps.params

	if !ps.hasDigit {
		if params.count >= maxParams {
			return
		}

		params.vals[params.count] = 0
		params.sub[params.count] = ps.nextSub
		params.count++
		ps.hasDigit = true
	}

	val := &params.vals[params.count-1]
	*val = min(*val*10+int(value-'0'), maxParamValue)
}

func (ps *Parser) separator(sub bool) {
	params := &ps.params

	if !ps.hasDigit && params.count < maxParams {
		params.vals[params.count] = 0
		params.sub[params.count] = ps.nextSub
		params.count++
	}

	ps.hasDigit = false
	ps.nextSub = sub
}

func (ps *Parser) dispatchCSI(final byte) {
	ps.handler.CSI(&ps.params, ps.inter[:ps.interLen], final)
	ps.state = stateGround
}

func (ps *Parser) collect(value byte) {
	if ps.interLen < maxIntermediates {
		ps.inter[ps.interLen] = value
		ps.interLen++
	}
}

func (ps *Parser) clear() {
	ps.params.reset()
	ps.hasDigit = false
	ps.nextSub = false
	ps.interLen = 0
}
