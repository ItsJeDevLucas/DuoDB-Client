// Command duodb is the DuoDB command-line client (duodb.exe on Windows).
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ItsJeDevLucas/duodb-client/client"
)

var version = "0.1.0-dev"

const help = `Commands:
  collections                                 list collections
  insert  <coll> <json>                       add a document
  get     <coll> <id>                         read a document
  find    <coll> [filter-json] [sort=field|-field] [limit=n]
  patch   <coll> <id> <json>                  merge fields ("a.b": 1, "x": null removes)
  replace <coll> <id> <json>                  overwrite a document
  delete  <coll> <id>                         remove a document
  kv get  <bucket> <key>
  kv set  <bucket> <key> <value> [ttl=seconds]
  kv del  <bucket> <key>
  kv ls   <bucket> [prefix]
  index ls   <coll>                           list indexes
  index add  <coll> <field>[,field...] [unique] [name=x]
  index drop <coll> <name>
  sql     <query>                             run SQL, e.g. sql SELECT * FROM users LIMIT 5
  ping                                        check the connection
  help, exit

Filters: {"age": {"$gte": 18}, "job.name": "police", "_id": {"$in": ["a","b"]}}
Operators: $eq $ne $gt $gte $lt $lte $in $exists
`

func main() {
	host := flag.String("host", envOr("DUODB_HOST", "http://127.0.0.1:8090"), "server URL (env DUODB_HOST)")
	token := flag.String("token", os.Getenv("DUODB_TOKEN"), "auth token (env DUODB_TOKEN)")
	exec := flag.String("e", "", "run one command and exit")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "DuoDB client %s\n\nUsage: duodb [flags] [command]\n\nFlags:\n", version)
		flag.PrintDefaults()
		fmt.Fprint(os.Stderr, "\n"+help)
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("duodb", version)
		return
	}
	c := client.New(*host, *token)

	cmd := *exec
	if cmd == "" && flag.NArg() > 0 {
		cmd = strings.Join(flag.Args(), " ")
	}
	if cmd != "" {
		if err := runLine(c, cmd, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	repl(c, *host)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func repl(c *client.Client, host string) {
	fmt.Printf("DuoDB client %s, connecting to %s\n", version, host)
	if v, err := c.Health(); err != nil {
		fmt.Println("warning: server not reachable:", err)
	} else {
		fmt.Println("connected to server", v)
	}
	fmt.Println(`Type "help" for commands.`)
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 16<<20)
	for {
		fmt.Print("duodb> ")
		if !in.Scan() {
			fmt.Println()
			return
		}
		line := strings.TrimSpace(in.Text())
		if line == "" {
			continue
		}
		if line == "exit" || line == "quit" {
			return
		}
		if err := runLine(c, line, os.Stdout); err != nil {
			fmt.Println("error:", err)
		}
	}
}

var errUsage = errors.New(`wrong arguments; type "help"`)

// nextWord splits off the first space-separated word.
func nextWord(s string) (string, string) {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i], strings.TrimSpace(s[i+1:])
	}
	return s, ""
}

// nextJSON splits off one JSON value from the start of s.
func nextJSON(s string) (client.Document, string, error) {
	s = strings.TrimSpace(s)
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var d client.Document
	if err := dec.Decode(&d); err != nil {
		return nil, "", fmt.Errorf("invalid JSON object: %w", err)
	}
	if d == nil {
		return nil, "", errors.New("expected a JSON object")
	}
	return d, strings.TrimSpace(s[dec.InputOffset():]), nil
}

func printJSON(w io.Writer, v any) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	w.Write(buf.Bytes())
}

func runLine(c *client.Client, line string, w io.Writer) error {
	cmd, rest := nextWord(line)
	switch strings.ToLower(cmd) {
	case "help", "?":
		fmt.Fprint(w, help)
	case "ping":
		v, err := c.Health()
		if err != nil {
			return err
		}
		fmt.Fprintln(w, "ok, server", v)
	case "collections":
		cs, err := c.Collections()
		if err != nil {
			return err
		}
		for _, n := range cs {
			fmt.Fprintln(w, n)
		}
	case "insert":
		coll, rest := nextWord(rest)
		if coll == "" {
			return errUsage
		}
		doc, _, err := nextJSON(rest)
		if err != nil {
			return err
		}
		id, err := c.Insert(coll, doc)
		if err != nil {
			return err
		}
		fmt.Fprintln(w, "inserted", id)
	case "get":
		coll, rest := nextWord(rest)
		id, _ := nextWord(rest)
		if coll == "" || id == "" {
			return errUsage
		}
		doc, err := c.Get(coll, id)
		if err != nil {
			return err
		}
		printJSON(w, doc)
	case "find":
		coll, rest := nextWord(rest)
		if coll == "" {
			return errUsage
		}
		var filter client.Document
		if strings.HasPrefix(rest, "{") {
			var err error
			if filter, rest, err = nextJSON(rest); err != nil {
				return err
			}
		}
		var opts client.FindOptions
		for _, f := range strings.Fields(rest) {
			k, v, ok := strings.Cut(f, "=")
			switch {
			case ok && k == "sort":
				opts.Sort = v
			case ok && k == "limit":
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 {
					return fmt.Errorf("limit must be a number")
				}
				opts.Limit = n
			default:
				return errUsage
			}
		}
		docs, err := c.Find(coll, filter, opts)
		if err != nil {
			return err
		}
		printJSON(w, docs)
		fmt.Fprintf(w, "(%d documents)\n", len(docs))
	case "patch", "replace":
		coll, rest := nextWord(rest)
		id, rest := nextWord(rest)
		if coll == "" || id == "" {
			return errUsage
		}
		doc, _, err := nextJSON(rest)
		if err != nil {
			return err
		}
		if strings.ToLower(cmd) == "patch" {
			err = c.Patch(coll, id, doc)
		} else {
			err = c.Replace(coll, id, doc)
		}
		if err != nil {
			return err
		}
		fmt.Fprintln(w, "ok")
	case "delete":
		coll, rest := nextWord(rest)
		id, _ := nextWord(rest)
		if coll == "" || id == "" {
			return errUsage
		}
		if err := c.Delete(coll, id); err != nil {
			return err
		}
		fmt.Fprintln(w, "deleted", id)
	case "kv":
		return runKV(c, rest, w)
	case "index", "indexes":
		return runIndex(c, rest, w)
	case "sql":
		if strings.TrimSpace(rest) == "" {
			return errUsage
		}
		results, err := c.SQL(rest)
		for _, r := range results {
			printSQL(w, r)
		}
		return err
	default:
		return fmt.Errorf("unknown command %q; type \"help\"", cmd)
	}
	return nil
}

func runKV(c *client.Client, rest string, w io.Writer) error {
	sub, rest := nextWord(rest)
	bucket, rest := nextWord(rest)
	if bucket == "" {
		return errUsage
	}
	switch strings.ToLower(sub) {
	case "get":
		key, _ := nextWord(rest)
		v, ok, err := c.KVGet(bucket, key)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("not found")
		}
		fmt.Fprintln(w, v)
	case "set":
		key, rest := nextWord(rest)
		if key == "" {
			return errUsage
		}
		value, ttl := rest, time.Duration(0)
		if i := strings.LastIndex(rest, " ttl="); i >= 0 {
			secs, err := strconv.Atoi(rest[i+5:])
			if err != nil || secs < 0 {
				return errors.New("ttl must be a number of seconds")
			}
			value, ttl = strings.TrimSpace(rest[:i]), time.Duration(secs)*time.Second
		}
		if err := c.KVSet(bucket, key, value, ttl); err != nil {
			return err
		}
		fmt.Fprintln(w, "ok")
	case "del":
		key, _ := nextWord(rest)
		if err := c.KVDelete(bucket, key); err != nil {
			return err
		}
		fmt.Fprintln(w, "ok")
	case "ls":
		keys, err := c.KVList(bucket, rest)
		if err != nil {
			return err
		}
		for _, k := range keys {
			fmt.Fprintln(w, k)
		}
	default:
		return errUsage
	}
	return nil
}

// printSQL prints a SQL result as an aligned text table.
func printSQL(w io.Writer, r client.SQLResult) {
	if r.Columns == nil {
		msg := fmt.Sprintf("%d rows affected", r.Affected)
		if r.Affected == 1 {
			msg = "1 row affected"
		}
		if r.InsertID != 0 {
			msg += fmt.Sprintf(", insert id %d", r.InsertID)
		}
		fmt.Fprintln(w, msg)
		return
	}
	text := func(v any) string {
		switch x := v.(type) {
		case nil:
			return "NULL"
		case string:
			return x
		case json.Number:
			return x.String()
		}
		b, _ := json.Marshal(v)
		return string(b)
	}
	width := make([]int, len(r.Columns))
	for i, c := range r.Columns {
		width[i] = len(c.Name)
	}
	cells := make([][]string, len(r.Rows))
	for i, row := range r.Rows {
		cells[i] = make([]string, len(row))
		for j, v := range row {
			s := strings.ReplaceAll(text(v), "\n", " ")
			if len([]rune(s)) > 60 {
				s = string([]rune(s)[:59]) + "…"
			}
			cells[i][j] = s
			if n := len([]rune(s)); j < len(width) && n > width[j] {
				width[j] = n
			}
		}
	}
	line := func(vals []string) {
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = v + strings.Repeat(" ", width[i]-len([]rune(v)))
		}
		fmt.Fprintln(w, strings.TrimRight(strings.Join(parts, "  "), " "))
	}
	names := make([]string, len(r.Columns))
	rules := make([]string, len(r.Columns))
	for i, c := range r.Columns {
		names[i], rules[i] = c.Name, strings.Repeat("-", width[i])
	}
	line(names)
	line(rules)
	for _, row := range cells {
		line(row)
	}
	fmt.Fprintf(w, "(%d rows)\n", len(r.Rows))
}

func runIndex(c *client.Client, rest string, w io.Writer) error {
	sub, rest := nextWord(rest)
	coll, rest := nextWord(rest)
	if coll == "" {
		return errUsage
	}
	switch strings.ToLower(sub) {
	case "ls", "list":
		list, err := c.Indexes(coll)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			fmt.Fprintln(w, "no indexes")
		}
		for _, ix := range list {
			kind := "index"
			switch {
			case ix.Source == "sql":
				kind = "sql key"
			case ix.Unique:
				kind = "unique"
			}
			fmt.Fprintf(w, "%-24s %-8s %s\n", ix.Name, kind, strings.Join(ix.Fields, ", "))
		}
	case "add", "create":
		fieldsArg, rest := nextWord(rest)
		if fieldsArg == "" {
			return errUsage
		}
		var fields []string
		for _, f := range strings.Split(fieldsArg, ",") {
			if f = strings.TrimSpace(f); f != "" {
				fields = append(fields, f)
			}
		}
		unique, name := false, ""
		for _, opt := range strings.Fields(rest) {
			switch {
			case strings.EqualFold(opt, "unique"):
				unique = true
			case strings.HasPrefix(opt, "name="):
				name = opt[len("name="):]
			default:
				return errUsage
			}
		}
		if err := c.CreateIndex(coll, name, fields, unique); err != nil {
			return err
		}
		fmt.Fprintln(w, "index created")
	case "drop", "del", "rm":
		name, _ := nextWord(rest)
		if name == "" {
			return errUsage
		}
		if err := c.DropIndex(coll, name); err != nil {
			return err
		}
		fmt.Fprintln(w, "index dropped")
	default:
		return errUsage
	}
	return nil
}
