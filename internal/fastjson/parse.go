package fastjson

import (
	"strconv"
	"unsafe"

	"rinha/internal/vectorize"
)

type cursor struct {
	b []byte
	i int
}

func (c *cursor) skipWs() {
	for c.i < len(c.b) {
		switch c.b[c.i] {
		case ' ', '\t', '\n', '\r':
			c.i++
		default:
			return
		}
	}
}

func (c *cursor) parseStringRaw() []byte {
	c.i++ // opening quote
	start := c.i
	for c.i < len(c.b) {
		ch := c.b[c.i]
		if ch == '\\' {
			c.i += 2
			continue
		}
		if ch == '"' {
			s := c.b[start:c.i]
			c.i++
			return s
		}
		c.i++
	}
	return c.b[start:c.i]
}

func (c *cursor) parseNumber() float64 {
	c.skipWs()
	start := c.i
	for c.i < len(c.b) {
		ch := c.b[c.i]
		if (ch >= '0' && ch <= '9') || ch == '-' || ch == '+' || ch == '.' || ch == 'e' || ch == 'E' {
			c.i++
			continue
		}
		break
	}
	s := c.b[start:c.i]
	f, _ := strconv.ParseFloat(unsafe.String(unsafe.SliceData(s), len(s)), 64)
	return f
}

func (c *cursor) skipValue() {
	c.skipWs()
	if c.i >= len(c.b) {
		return
	}
	switch c.b[c.i] {
	case '"':
		c.parseStringRaw()
	case '{':
		c.skipContainer('{', '}')
	case '[':
		c.skipContainer('[', ']')
	case 't':
		c.i += 4
	case 'f':
		c.i += 5
	case 'n':
		c.i += 4
	default:
		c.parseNumber()
	}
}

func (c *cursor) skipContainer(open, close byte) {
	depth := 0
	for c.i < len(c.b) {
		ch := c.b[c.i]
		switch ch {
		case '"':
			c.parseStringRaw()
			continue
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				c.i++
				return
			}
		}
		c.i++
	}
}

func (c *cursor) enterObject() bool {
	c.skipWs()
	if c.i < len(c.b) && c.b[c.i] == '{' {
		c.i++
		return true
	}
	if c.i < len(c.b) && c.b[c.i] == 'n' {
		c.i += 4
	}
	return false
}

func (c *cursor) nextKey() ([]byte, bool) {
	c.skipWs()
	for c.i < len(c.b) {
		switch c.b[c.i] {
		case ',':
			c.i++
			c.skipWs()
		case '}':
			c.i++
			return nil, false
		case '"':
			key := c.parseStringRaw()
			c.skipWs()
			if c.i < len(c.b) && c.b[c.i] == ':' {
				c.i++
			}
			return key, true
		default:
			c.i++
		}
	}
	return nil, false
}

func eq(b []byte, s string) bool {
	return string(b) == s
}

func Parse(body []byte, r *vectorize.Raw) {
	r.HasLast = false
	r.KnownMerchants = r.KnownMerchants[:0]
	c := cursor{b: body}
	if !c.enterObject() {
		return
	}
	for {
		key, ok := c.nextKey()
		if !ok {
			return
		}
		switch {
		case eq(key, "transaction"):
			parseTransaction(&c, r)
		case eq(key, "customer"):
			parseCustomer(&c, r)
		case eq(key, "merchant"):
			parseMerchant(&c, r)
		case eq(key, "terminal"):
			parseTerminal(&c, r)
		case eq(key, "last_transaction"):
			parseLast(&c, r)
		default:
			c.skipValue()
		}
	}
}

func parseTransaction(c *cursor, r *vectorize.Raw) {
	if !c.enterObject() {
		return
	}
	for {
		key, ok := c.nextKey()
		if !ok {
			return
		}
		switch {
		case eq(key, "amount"):
			r.Amount = c.parseNumber()
		case eq(key, "installments"):
			r.Installments = int(c.parseNumber())
		case eq(key, "requested_at"):
			c.skipWs()
			r.RequestedAt = c.parseStringRaw()
		default:
			c.skipValue()
		}
	}
}

func parseCustomer(c *cursor, r *vectorize.Raw) {
	if !c.enterObject() {
		return
	}
	for {
		key, ok := c.nextKey()
		if !ok {
			return
		}
		switch {
		case eq(key, "avg_amount"):
			r.AvgAmount = c.parseNumber()
		case eq(key, "tx_count_24h"):
			r.TxCount24h = int(c.parseNumber())
		case eq(key, "known_merchants"):
			parseKnown(c, r)
		default:
			c.skipValue()
		}
	}
}

func parseKnown(c *cursor, r *vectorize.Raw) {
	c.skipWs()
	if c.i >= len(c.b) || c.b[c.i] != '[' {
		c.skipValue()
		return
	}
	c.i++
	for c.i < len(c.b) {
		c.skipWs()
		switch c.b[c.i] {
		case ']':
			c.i++
			return
		case ',':
			c.i++
		case '"':
			r.KnownMerchants = append(r.KnownMerchants, c.parseStringRaw())
		default:
			c.i++
		}
	}
}

func parseMerchant(c *cursor, r *vectorize.Raw) {
	if !c.enterObject() {
		return
	}
	for {
		key, ok := c.nextKey()
		if !ok {
			return
		}
		switch {
		case eq(key, "id"):
			c.skipWs()
			r.MerchantID = c.parseStringRaw()
		case eq(key, "mcc"):
			c.skipWs()
			r.MCC = c.parseStringRaw()
		case eq(key, "avg_amount"):
			r.MerchantAvg = c.parseNumber()
		default:
			c.skipValue()
		}
	}
}

func parseTerminal(c *cursor, r *vectorize.Raw) {
	if !c.enterObject() {
		return
	}
	for {
		key, ok := c.nextKey()
		if !ok {
			return
		}
		switch {
		case eq(key, "is_online"):
			c.skipWs()
			r.IsOnline = c.i < len(c.b) && c.b[c.i] == 't'
			c.skipValue()
		case eq(key, "card_present"):
			c.skipWs()
			r.CardPresent = c.i < len(c.b) && c.b[c.i] == 't'
			c.skipValue()
		case eq(key, "km_from_home"):
			r.KmFromHome = c.parseNumber()
		default:
			c.skipValue()
		}
	}
}

func parseLast(c *cursor, r *vectorize.Raw) {
	c.skipWs()
	if c.i < len(c.b) && c.b[c.i] == 'n' {
		c.i += 4
		return
	}
	if !c.enterObject() {
		return
	}
	r.HasLast = true
	for {
		key, ok := c.nextKey()
		if !ok {
			return
		}
		switch {
		case eq(key, "timestamp"):
			c.skipWs()
			r.LastTimestamp = c.parseStringRaw()
		case eq(key, "km_from_current"):
			r.KmFromCurrent = c.parseNumber()
		default:
			c.skipValue()
		}
	}
}
