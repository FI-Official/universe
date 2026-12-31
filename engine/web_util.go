package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// ---------- util HTTP ----------
func send(w http.ResponseWriter, o any, code ...int) {
	c := 200
	if len(code) > 0 {
		c = code[0]
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(c)
	w.Write(jenc(o))
}
func body(r *http.Request, max int64) []byte {
	b, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, max))
	if err != nil {
		var mb *http.MaxBytesError
		if errors.As(err, &mb) {
			throw("Isi permintaan terlalu besar")
		}
		must(err)
	}
	return b
}
func jbody(r *http.Request) M {
	b := body(r, 200e6)
	if len(bytes.TrimSpace(b)) == 0 {
		return M{}
	}
	v, err := jdec(b)
	if err != nil {
		throw("%v", err)
	}
	m, _ := v.(M)
	if m == nil {
		m = M{}
	}
	return m
}
func jparse(s any, what string) M {
	str := strings.TrimSpace(gs(s))
	if str == "" {
		return M{}
	}
	v, err := jdec([]byte(str))
	if err != nil {
		throw("%s bukan JSON yang valid", what)
	}
	m, _ := v.(M)
	if m == nil {
		return M{}
	}
	return m
}

// merge: null di extra body = hapus field default (mis. {"stream_options":null})
func merge(a, b M) M {
	for k, v := range b {
		if v == nil {
			delete(a, k)
		} else if vm, ok := v.(M); ok && gm(a[k]) != nil {
			merge(a[k].(M), vm)
		} else {
			a[k] = v
		}
	}
	return a
}

var reDurl = regexp.MustCompile(`(?s)^data:([^;]+);base64,(.*)$`)

func durl(u any) any {
	m := reDurl.FindStringSubmatch(gs(u))
	if m == nil {
		return nil
	}
	return M{"mime": m[1], "data": m[2]}
}
func wav(pcm []byte, rate uint32) []byte { // PCM 16-bit mono -> WAV supaya bisa diputar browser
	h := make([]byte, 44)
	copy(h, "RIFF")
	binary.LittleEndian.PutUint32(h[4:], uint32(36+len(pcm)))
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 1)
	binary.LittleEndian.PutUint16(h[22:], 1)
	binary.LittleEndian.PutUint32(h[24:], rate)
	binary.LittleEndian.PutUint32(h[28:], rate*2)
	binary.LittleEndian.PutUint16(h[32:], 2)
	binary.LittleEndian.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], uint32(len(pcm)))
	return append(h, pcm...)
}

// sseEach: baca aliran SSE, panggil f untuk tiap pesan data (gabungan baris data:). f mengembalikan false untuk berhenti.
func sseEach(rd io.Reader, f func(string) bool) error {
	var data []string
	br := newLineReader(rd)
	for {
		l, err := br.line()
		if l != "" || err == nil {
			if l == "" {
				if len(data) > 0 {
					if !f(strings.Join(data, "\n")) {
						return nil
					}
				}
				data = nil
			} else if strings.HasPrefix(l, "data:") {
				d := l[5:]
				d = strings.TrimPrefix(d, " ")
				data = append(data, d)
			}
		}
		if err != nil {
			if len(data) > 0 {
				f(strings.Join(data, "\n"))
			}
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

type lineReader struct {
	r   io.Reader
	buf []byte
	eof error
}

func newLineReader(r io.Reader) *lineReader { return &lineReader{r: r} }

// line: satu baris tanpa \r\n; di akhir aliran mengembalikan sisa (mungkin kosong) bersama io.EOF.
func (l *lineReader) line() (string, error) {
	for {
		if i := bytes.IndexByte(l.buf, '\n'); i >= 0 {
			s := strings.TrimSuffix(string(l.buf[:i]), "\r")
			l.buf = l.buf[i+1:]
			return s, nil
		}
		if l.eof != nil {
			s := strings.TrimSuffix(string(l.buf), "\r")
			l.buf = nil
			return s, l.eof
		}
		tmp := make([]byte, 32*1024)
		n, err := l.r.Read(tmp)
		l.buf = append(l.buf, tmp[:n]...)
		if err != nil {
			l.eof = err
		}
	}
}

var _ = sort.Strings
var _ = sha1.New
var _ = hex.EncodeToString
var _ = base64.StdEncoding
var _ = multipart.NewWriter
var _ = textproto.MIMEHeader{}
var _ = url.Parse
var _ = net.Listen
var _ context.Context
