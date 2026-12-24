package transfers

import "testing"

func TestJavaUUIDSignedLockOrder(t *testing.T) {
	negative := "80000000-0000-0000-0000-000000000001"
	positive := "7fffffff-ffff-ffff-ffff-ffffffffffff"
	if !javaUUIDLess(negative, positive) {
		t.Fatal("Java UUID order compares the signed most-significant word first")
	}
	if javaUUIDLess(positive, negative) {
		t.Fatal("positive UUID must follow negative UUID in Java signed order")
	}
	if javaUUIDLess(negative, negative) {
		t.Fatal("equal UUIDs must not compare less")
	}
}
