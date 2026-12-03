package jobs_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/andrewcgraves/civic-scanner/api/internal/jobs"
)

func TestEnqueueWebhookTest(t *testing.T) {
	id := uuid.New()
	ins := &recordingInserter{}
	if err := (jobs.EnqueueWebhookTest{Client: ins}).WebhookTestQueued(t.Context(), nil, id); err != nil {
		t.Fatal(err)
	}
	if err := (jobs.EnqueueWebhookTest{Client: ins, Queue: "elsewhere"}).WebhookTestQueued(t.Context(), nil, id); err != nil {
		t.Fatal(err)
	}
	if len(ins.args) != 2 || ins.args[0] != (jobs.DeliverWebhookTestArgs{TestID: id}) || ins.opts[0].Queue != jobs.WebhookQueue || ins.opts[1].Queue != "elsewhere" {
		t.Errorf("inserted %+v with %+v", ins.args, ins.opts)
	}
	ins.err = errors.New("boom")
	if err := (jobs.EnqueueWebhookTest{Client: ins}).WebhookTestQueued(t.Context(), nil, id); err == nil {
		t.Error("an insert error was swallowed")
	}
}
