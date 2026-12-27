package webhooks

import "testing"

// The example of the public documentation.
func TestSignature(t *testing.T) {
	const want = "sha256=a4771c39fbe90f317c7824e83ddef3caae9cb3d976c214ace1f2937e133263c9"
	if got := signature("It's a Secret to Everybody", []byte("Hello World!")); got != want {
		t.Errorf("got %s", got)
	}
}
