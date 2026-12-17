// Package planfiles lists the files of a plan directory and confines a
// plan-relative path to it. It is the read side of the plan file tree the
// dashboard shows: List walks the plan dir (sub-folders included, dot-names
// skipped, symlinks never followed) and Resolve turns a ?path= into an absolute
// path that is guaranteed to lie inside the plan dir.
package planfiles
