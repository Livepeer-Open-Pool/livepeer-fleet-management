package runtime

import (
	"flag"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// testFiles lists the files tests send: the samples fleet control comes
// with, and the operator's uploads.
func (c *command) testFiles(args []string) error {
	if err := want(args, 0, "test-files"); err != nil {
		return err
	}
	var files contracts.TestFileList
	if err := c.call(http.MethodGet, "/v1/test-files", nil, &files); err != nil {
		return err
	}
	return c.show(files, func(w io.Writer) {
		rows := [][]string{}
		for _, f := range files.Files {
			about := f.About
			if !f.Sample {
				about = "uploaded " + f.CreatedAt
			}
			rows = append(rows, []string{f.ID, f.Name, f.ContentType, strconv.FormatInt(f.Size, 10), about})
		}
		table(w, []string{"ID", "NAME", "TYPE", "SIZE", "ABOUT"}, rows)
	})
}

// testFile uploads a file for tests to send, which a test then names by the
// id fleet control gives it.
func (c *command) testFile(args []string) error {
	const how = "test-file upload <path> [--type media/type]"
	if len(args) == 0 || args[0] != "upload" {
		return fmt.Errorf("%w: fleet %s", errUsage, how)
	}
	fs := flag.NewFlagSet("test-file upload", flag.ContinueOnError)
	kind := fs.String("type", "", "its media type, such as audio/wav; else from its name, else from what it holds")
	rest, err := parse(fs, args[1:])
	if err != nil {
		return err
	}
	if err := want(rest, 1, how); err != nil {
		return err
	}
	data, err := c.env.ReadFile(rest[0])
	if err != nil {
		return err
	}
	name := filepath.Base(rest[0])
	contentType := *kind
	if contentType == "" {
		contentType = mime.TypeByExtension(filepath.Ext(name))
	}
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	var f contracts.TestFile
	if err := c.env.Client.Upload(c.ctx, "/v1/test-files", "file", name, contentType, data, &f); err != nil {
		return err
	}
	return c.show(f, func(w io.Writer) {
		fmt.Fprintf(w, "test file %s kept: %s (%s, %d bytes)\n", f.ID, f.Name, f.ContentType, f.Size)
	})
}
