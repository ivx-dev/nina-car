package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	panelv1 "github.com/nina-ai-dev/fsttm-live/api/panel/v1"
	"google.golang.org/protobuf/encoding/protojson"
)

// ask types a line to her as she is, with her own model, and prints what she calls and what she says, until she has
// answered and quiet goes by (a deed that fails is said a little later). Where there is no microphone, this is how she
// is spoken to.
func ask(sock, line string, wait, quiet time.Duration, asJSON bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer cc.Close()
	her := panelv1.NewPanelClient(cc)
	stream, err := her.Stream(ctx, grpc.WaitForReady(true))
	if err != nil {
		return fmt.Errorf("her panel at %s: %w", sock, err)
	}
	events, ended := make(chan *panelv1.Event), make(chan error, 1)
	go func() {
		for {
			e, err := stream.Recv()
			if err != nil {
				ended <- err
				return
			}
			select {
			case events <- e:
			case <-ctx.Done():
				return
			}
		}
	}()
	select { // her status comes first: from here on nothing of hers is missed
	case <-events:
	case err := <-ended:
		return err
	}
	began := time.Now()
	if asJSON {
		b, _ := json.Marshal(map[string]any{"at": 0, "typed": line})
		fmt.Println(string(b))
	} else {
		fmt.Printf("YOU  %s\n", line)
	}
	if _, err := her.Do(ctx, &panelv1.Action{Action: "type", Arg: line}); err != nil {
		return err
	}
	answered := false
	over := time.NewTimer(wait)
	for {
		select {
		case e := <-events:
			at := time.Since(began).Seconds()
			if asJSON {
				fmt.Printf("{\"at\":%.3f,\"event\":%s}\n", at, must(protojson.Marshal(e)))
			}
			if t := e.GetTool(); t != nil && !asJSON {
				args := map[string]string{}
				for _, a := range t.Args {
					args[a.Key] = a.Value
				}
				b, _ := json.Marshal(args)
				fmt.Printf("%5.1fs CALLS %s %s -> %s: %s\n", at, t.Name, b, t.GetResult().GetStatus(), t.GetResult().GetText())
			}
			if r := e.GetReplyDone(); r != nil && strings.TrimSpace(r.Said) != "" {
				if !asJSON {
					fmt.Printf("%5.1fs NINA %s\n", at, strings.TrimSpace(r.Said))
				}
				answered = true
				over.Reset(quiet)
			}
		case err := <-ended:
			return err
		case <-over.C:
			if !answered {
				return errors.New("she did not answer")
			}
			return nil
		}
	}
}

func act(sock, words string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer cc.Close()
	what, arg, _ := strings.Cut(words, " ")
	_, err = panelv1.NewPanelClient(cc).Do(ctx, &panelv1.Action{Action: what, Arg: arg}, grpc.WaitForReady(true))
	return err
}

// watchCards prints, for d, every card of hers her panel tells (her event "card": its view as every screen draws it)
// and every tool she calls, one JSON line each with the seconds since it began: what a view of hers would be told.
func watchCards(sock string, d time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer cc.Close()
	stream, err := panelv1.NewPanelClient(cc).Stream(ctx, grpc.WaitForReady(true))
	if err != nil {
		return fmt.Errorf("her panel at %s: %w", sock, err)
	}
	began := time.Now()
	for {
		e, err := stream.Recv()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		var what string
		var b []byte
		switch {
		case e.GetCard() != nil:
			what, b = "CARD", must(protojson.Marshal(e.GetCard()))
		case e.GetTool() != nil:
			what, b = "TOOL", must(protojson.Marshal(e.GetTool()))
		default:
			continue
		}
		fmt.Printf("%6.2fs %s %s\n", time.Since(began).Seconds(), what, b)
	}
}

func must(b []byte, _ error) []byte { return b }
