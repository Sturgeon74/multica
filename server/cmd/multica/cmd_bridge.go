package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/multica-ai/multica/server/internal/cli"
	"github.com/spf13/cobra"
)

func init() {
	c := &cobra.Command{Use: "bridge capabilities|apply", Short: "Conditional non-executing issue synchronization", Args: cobra.ExactArgs(1), RunE: runBridge}
	c.Flags().String("output", "json", "JSON only")
	issueCmd.AddCommand(c)
}
func runBridge(cmd *cobra.Command, args []string) error {
	client, err := newAPIClient(cmd)
	if err != nil {
		return err
	}
	ctx, cancel := cli.APIContext(context.Background())
	defer cancel()
	const path = "/api/issues/bridge-sync"
	var response json.RawMessage
	switch args[0] {
	case "capabilities":
		err = client.GetJSON(ctx, path, &response)
	case "apply":
		data, e := io.ReadAll(io.LimitReader(cmd.InOrStdin(), (512<<10)+1))
		if e != nil || len(data) > 512<<10 || !json.Valid(data) {
			return fmt.Errorf("expected bridge JSON on stdin")
		}
		err = client.PostJSON(ctx, path, json.RawMessage(data), &response)
	default:
		return fmt.Errorf("expected capabilities or apply")
	}
	if err != nil {
		var failure *cli.HTTPError
		if errors.As(err, &failure) && failure.StatusCode == http.StatusConflict && json.Valid([]byte(failure.Body)) {
			response = json.RawMessage(failure.Body)
		} else {
			return err
		}
	}
	return json.NewEncoder(cmd.OutOrStdout()).Encode(response)
}
