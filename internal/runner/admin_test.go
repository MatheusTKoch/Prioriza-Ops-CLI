package runner

import "testing"

type fakeAdmin struct {
	admin bool
}

func (f fakeAdmin) IsAdmin() bool {
	return f.admin
}

func TestSetAdminCheckerMock(t *testing.T) {
	t.Cleanup(func() {
		SetAdminChecker(nil)
	})

	SetAdminChecker(fakeAdmin{admin: true})
	if !IsAdmin() {
		t.Fatal("expected mocked admin=true")
	}

	SetAdminChecker(fakeAdmin{admin: false})
	if IsAdmin() {
		t.Fatal("expected mocked admin=false")
	}
}
