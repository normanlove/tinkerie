package updatie

import (
	"bufio"
	"io"
	"os"
)

func pipePair() (*os.File, *os.File) {
	r, w, err := os.Pipe()
	if err != nil {
		panic(err)
	}
	return r, w
}

func readLines(r io.Reader, line func(string)) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		if t := sc.Text(); t != "" {
			line(t)
		}
	}
}
