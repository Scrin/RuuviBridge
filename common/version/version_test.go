package version

import (
	"bytes"
	"io"
	"os"
	"testing"
)

func TestPrint(t *testing.T) {
	old := Version
	Version = "test-version"
	defer func() { Version = old }()

	stdout := os.Stdout
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = write
	Print()
	write.Close()
	os.Stdout = stdout

	output, err := io.ReadAll(read)
	read.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(output, []byte("Version: test-version\n")) {
		t.Errorf("Print output = %q", output)
	}
}
