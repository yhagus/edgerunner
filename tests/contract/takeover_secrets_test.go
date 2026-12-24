//go:build contract

package contract

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// A person takes over while a call of the agent is under way that Playwright
// does not pause. Nothing of what they type may reach the model.
func TestModelSeesNothingOfAPersonsLogin(t *testing.T) {
	t.Parallel()
	shop, rule := newLoginShop(t)
	model := newLLM(t)
	s := newStage(t, shop, shop, []protocol.Destination{rule, model.rule}, nil)
	s.stack.KeepSecret(loginPassword, loginSession, loginInterim, loginToken)

	const tool = "mcp__platform__browser_explore"
	const waiting = 8 * time.Second
	watching, waits, answered := make(chan struct{}), make(chan struct{}), make(chan struct{})
	model.decide = func(n int, _ string) reply {
		switch n {
		case 0:
			return use(tool, map[string]any{})
		case 1:
			<-watching
			close(waits)
			return use(tool, map[string]any{"steps": []map[string]any{{"action": "wait", "milliseconds": waiting.Milliseconds()}}})
		case 2:
			close(answered)
			return use(tool, map[string]any{"close": true})
		default:
			return say("The shop works.")
		}
	}
	turnPath, run := s.explore(t, model, "Look around")
	run = s.await(t, run.ID, func(r testRun) bool { return r.Preview == "live" })
	path := s.project + "/test-runs/" + run.ID
	preview := s.api.OpenPreview(t, path, s.engineer)
	screen := support.WatchScreen(t, preview)
	screen.Await(t, "the login", showsLogin)
	close(watching)
	<-waits
	time.Sleep(2 * time.Second) // The step has begun.

	var held struct{ TakeoverID string }
	s.call(t, "POST", "/test-runs/"+run.ID+"/takeover", map[string]string{"viewerId": preview.ViewerID}, http.StatusOK, &held)
	time.Sleep(time.Second)
	clickAt(t, screen, 400, 115)
	typeText(t, screen, loginPassword)
	select {
	case <-answered: // The view was taken after the claim.
		t.Error("the call of the agent did not wait for the person")
	case <-time.After(waiting + 2*time.Second):
	}
	keepPicture(t, "9-before-enter", screen.Picture())
	pressKey(t, screen, keyEnter, true)
	pressKey(t, screen, keyEnter, false)
	time.Sleep(2 * time.Second) // The shop opens.
	keepPicture(t, "9-after-enter", screen.Picture())
	s.call(t, "POST", "/test-runs/"+run.ID+"/takeover/release", map[string]string{"takeoverId": held.TakeoverID}, http.StatusNoContent, nil)
	select {
	case <-answered:
	case <-time.After(time.Minute):
		t.Fatalf("the agent got no answer\n%s", s.worker.Logs())
	}
	run = s.await(t, run.ID, finished)

	told := model.bodies()
	for _, secret := range []string{loginPassword, loginPassword[:7], loginSession, loginInterim, loginToken} {
		if strings.Contains(told, secret) {
			t.Errorf("the model knows %s", secret)
		}
	}
	for _, want := range []string{"A person used the browser during these steps", "Title: Shop"} {
		if !strings.Contains(told, want) {
			t.Errorf("the model was not told %q but %.1500s", want, told[max(0, strings.LastIndex(told, "Test Run "+run.ID)-300):])
		}
	}
	s.wantNoLogin(t, run.ID)
	shown := s.api.Do(t, "GET", s.project+turnPath, s.engineer.AccessToken, nil)
	if !strings.Contains(string(shown.Body), "browser_explore") || strings.Contains(string(shown.Body), loginPassword) {
		t.Error("the Chat Thread has what the person typed")
	}
}

// A person signs in and saves nothing. The run must keep neither what they
// typed nor their session, wherever Playwright or the test recorded it before
// the platform knew it.
func TestRunForgetsALoginThatNobodySaved(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		cancel bool
		status string
	}{
		"released":  {false, "failed"},
		"cancelled": {true, "cancelled"}, // While the person has control.
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			shop, rule := newLoginShop(t)
			s := newStage(t, shop, shop, []protocol.Destination{rule}, nil)
			s.stack.KeepSecret(loginPassword, loginSession, loginInterim, loginToken)
			s.addTestSpec(t, "tests/browser/leaky.spec.ts", `
import { test, expect } from '@playwright/test';
test('buys', async ({ page, context }) => {
  page.on('request', (request) => { if (request.postData()) console.log('sent ' + request.postData()); });
  page.on('response', async (response) => console.log('got ' + (await response.allHeaders())['set-cookie']));
  await page.goto(process.env.WEB_BASE_URL!);
  await page.getByRole('button', { name: 'Buy' }).click();
  expect((await context.cookies())[0].value).toBe('something else');
});
`)
			run := s.launch(t, biz.PlaywrightLive, map[string]any{"files": []string{"tests/browser/leaky.spec.ts"}})
			preview := s.api.OpenPreview(t, s.project+"/test-runs/"+run.ID, s.engineer)
			screen := support.WatchScreen(t, preview)
			screen.Await(t, "the login", showsLogin)
			time.Sleep(time.Second) // The click on "Buy" waits by now.
			var held struct{ TakeoverID string }
			s.call(t, "POST", "/test-runs/"+run.ID+"/takeover", map[string]string{"viewerId": preview.ViewerID}, http.StatusOK, &held)
			time.Sleep(time.Second)
			clickAt(t, screen, 400, 115)
			typeText(t, screen, loginPassword)
			pressKey(t, screen, keyEnter, true)
			pressKey(t, screen, keyEnter, false)
			screen.Await(t, "the shop after the login", mostly(green))
			if c.cancel {
				s.call(t, "POST", "/test-runs/"+run.ID+"/cancel", nil, http.StatusOK, nil)
			} else {
				s.call(t, "POST", "/test-runs/"+run.ID+"/takeover/release", map[string]string{"takeoverId": held.TakeoverID}, http.StatusNoContent, nil)
			}
			if run = s.await(t, run.ID, finished); run.Status != c.status {
				t.Errorf("run = %+v, %+v", run, run.Failure)
			}
			s.wantNoLogin(t, run.ID)
			names := map[string]bool{}
			for _, a := range s.artifacts(t, run.ID) {
				names[a.Name] = true
				if a.Name == "run.log" && (!strings.Contains(string(a.content), "sent password=[REDACTED]") || !strings.Contains(string(a.content), "got sid=[REDACTED]")) {
					t.Errorf("run.log = %s", a.content)
				}
			}
			if len(names) < 3 || !names["run.log"] {
				t.Errorf("artifacts = %v, too few to prove anything", names)
			}
			results := s.api.Do(t, "GET", s.project+"/test-runs/"+run.ID+"/results", s.engineer.AccessToken, nil)
			for _, secret := range []string{loginPassword, loginSession, loginInterim, loginToken} {
				if strings.Contains(string(results.Body), secret) {
					t.Errorf("the results contain %s", secret)
				}
			}
		})
	}
}
