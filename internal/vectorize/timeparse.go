package vectorize

func atoiN(b []byte, start, n int) int {
	v := 0
	for i := 0; i < n; i++ {
		c := b[start+i]
		if c < '0' || c > '9' {
			return v
		}
		v = v*10 + int(c-'0')
	}
	return v
}

func daysFromCivil(y, m, d int) int64 {
	if m <= 2 {
		y--
	}
	var era int
	if y >= 0 {
		era = y / 400
	} else {
		era = (y - 399) / 400
	}
	yoe := y - era*400
	var mp int
	if m > 2 {
		mp = m - 3
	} else {
		mp = m + 9
	}
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return int64(era)*146097 + int64(doe) - 719468
}

func parseTS(b []byte) (epoch int64, hour, dow int, ok bool) {
	if len(b) < 19 {
		return 0, 0, 0, false
	}
	y := atoiN(b, 0, 4)
	mo := atoiN(b, 5, 2)
	d := atoiN(b, 8, 2)
	h := atoiN(b, 11, 2)
	mi := atoiN(b, 14, 2)
	s := atoiN(b, 17, 2)
	days := daysFromCivil(y, mo, d)
	epoch = days*86400 + int64(h)*3600 + int64(mi)*60 + int64(s)
	wsun := int((((days%7)+4)%7 + 7) % 7)
	dow = (wsun + 6) % 7
	return epoch, h, dow, true
}
