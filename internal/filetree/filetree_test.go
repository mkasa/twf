package filetree

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/wvanlint/twf/internal/glob"
)

func TestName(t *testing.T) {
	tree, err := InitFileTree("testdata")
	assert.Nil(t, err)
	assert.Equal(t, "testdata", tree.Name())
}

func TestIsDir(t *testing.T) {
	tree, err := InitFileTree("testdata")
	assert.Nil(t, err)
	assert.True(t, tree.IsDir())
}

func TestChildren(t *testing.T) {
	tree, err := InitFileTree("testdata")
	assert.Nil(t, err)
	children, err := tree.Children(nil)
	assert.Nil(t, err)
	childrenNames := []string{}
	for _, childTree := range children {
		childrenNames = append(childrenNames, childTree.Name())
	}
	assert.ElementsMatch(t, []string{"dir1", "dir2", "a"}, childrenNames)
}

func TestFindPath(t *testing.T) {
	root, err := InitFileTree("testdata")
	assert.Nil(t, err)

	node, err := root.FindPath("dir1/b")
	assert.Nil(t, err)
	assert.Equal(t, "b", node.Name())

	node, err = root.FindPath(".")
	assert.Nil(t, err)
	assert.Equal(t, root, node)

	wd, err := os.Getwd()
	assert.Nil(t, err)
	node, err = root.FindPath(filepath.Join(wd, "testdata/dir1/b"))
	assert.Nil(t, err)
	assert.Equal(t, "b", node.Name())

	node, err = root.FindPath(filepath.Join(wd, "testdata"))
	assert.Nil(t, err)
	assert.Equal(t, root, node)
}

func childNames(t *testing.T, tree *FileTree) []string {
	children, err := tree.Children(ByTypeAndName)
	assert.Nil(t, err)
	names := []string{}
	for _, child := range children {
		names = append(names, child.Name())
	}
	return names
}

func TestFilterGlob(t *testing.T) {
	root, err := InitFileTree("testdata")
	assert.Nil(t, err)
	node, err := root.FilterGlob("dir1/[a-c]")
	assert.Nil(t, err)
	assert.Equal(t, "b", node.Name())
	assert.Equal(t, "[a-c]", root.Filter())
	assert.Equal(t, []string{"b"}, childNames(t, node.Parent()))
	assert.True(t, node.Parent().Expanded())
	assert.Equal(t, []string{"dir1", "dir2", "a"}, childNames(t, root))

	// Like SetFilter, the last component hides files in the whole tree.
	root, err = InitFileTree("testdata")
	assert.Nil(t, err)
	node, err = root.FilterGlob("dir1/b*")
	assert.Nil(t, err)
	assert.Equal(t, "b", node.Name())
	assert.Equal(t, "b*", root.Filter())
	assert.Equal(t, []string{"dir1", "dir2"}, childNames(t, root))
	assert.Equal(t, []string{}, childNames(t, root.childrenByName["dir2"]))

	// Wildcards in directory components restrict those directories.
	root, err = InitFileTree("testdata")
	assert.Nil(t, err)
	node, err = root.FilterGlob("dir*/c")
	assert.Nil(t, err)
	assert.Equal(t, "c", node.Name())
	assert.Equal(t, "", root.Filter())
	assert.Equal(t, []string{"dir2"}, childNames(t, root))

	// A new pattern replaces the previous one.
	node, err = root.FilterGlob("dir1/*")
	assert.Nil(t, err)
	assert.Equal(t, "b", node.Name())
	assert.Equal(t, []string{"dir1", "dir2", "a"}, childNames(t, root))

	// Nothing matches a wildcard in a directory component: the tree is left
	// untouched.
	_, err = root.FilterGlob("dir*/x")
	assert.IsType(t, PathNotFound{}, err)
	assert.Equal(t, "*", root.Filter())
	assert.Equal(t, []string{"b"}, childNames(t, root.childrenByName["dir1"]))

	// Nothing matches a literal path either.
	_, err = root.FilterGlob("dir1/c")
	assert.IsType(t, PathNotFound{}, err)
	assert.Equal(t, "*", root.Filter())

	_, err = root.FilterGlob("dir1/[")
	assert.NotNil(t, err)
}

func TestFilterGlobLastOnlyWithoutMatch(t *testing.T) {
	// The matching files lie only in subdirectories: the filter still applies
	// and the cursor goes to the root.
	root, err := InitFileTree("testdata")
	assert.Nil(t, err)
	node, err := root.FilterGlob("[bc]")
	assert.Nil(t, err)
	assert.Equal(t, root, node)
	assert.Equal(t, "[bc]", root.Filter())
	assert.True(t, root.Expanded())
	assert.Equal(t, []string{"dir1", "dir2"}, childNames(t, root))
	assert.Equal(t, []string{"b"}, childNames(t, root.childrenByName["dir1"]))
	assert.Equal(t, []string{"c"}, childNames(t, root.childrenByName["dir2"]))

	// Nothing matches in the directory: the cursor goes to the directory.
	root, err = InitFileTree("testdata")
	assert.Nil(t, err)
	node, err = root.FilterGlob("dir2/[ab]")
	assert.Nil(t, err)
	assert.Equal(t, "dir2", node.Name())
	assert.True(t, node.Expanded())
	assert.Equal(t, "[ab]", root.Filter())
	assert.Equal(t, []string{}, childNames(t, node))
	assert.True(t, node.Visible())

	// It replaces an earlier restriction.
	root, err = InitFileTree("testdata")
	assert.Nil(t, err)
	_, err = root.FilterGlob("dir*/c")
	assert.Nil(t, err)
	_, err = root.FilterGlob("*.pdf")
	assert.Nil(t, err)
	assert.Equal(t, []string{"dir1", "dir2"}, childNames(t, root))

	// The directory must exist and be a directory.
	root, err = InitFileTree("testdata")
	assert.Nil(t, err)
	_, err = root.FilterGlob("dir3/*.pdf")
	assert.IsType(t, PathNotFound{}, err)
	_, err = root.FilterGlob("a/*.pdf")
	assert.IsType(t, PathNotFound{}, err)
	_, err = root.FilterGlob("a/x/*.pdf")
	assert.IsType(t, PathNotFound{}, err)
	assert.Equal(t, "", root.Filter())
}

func TestSetFilter(t *testing.T) {
	root, err := InitFileTree("testdata")
	assert.Nil(t, err)
	assert.Nil(t, root.Expand())
	dir1 := root.childrenByName["dir1"]
	assert.Nil(t, dir1.Expand())
	b := dir1.childrenByName["b"]

	assert.Nil(t, root.SetFilter("[ac]"))
	assert.Equal(t, []string{"dir1", "dir2", "a"}, childNames(t, root))
	assert.Equal(t, []string{}, childNames(t, dir1))
	assert.False(t, b.Visible())
	assert.True(t, dir1.Visible())

	// A new filter replaces the previous one.
	assert.Nil(t, root.SetFilter("b"))
	assert.Equal(t, []string{"dir1", "dir2"}, childNames(t, root))
	assert.Equal(t, []string{"b"}, childNames(t, dir1))

	assert.NotNil(t, root.SetFilter("["))
	assert.Equal(t, "b", root.Filter())

	assert.Nil(t, root.SetFilter(""))
	assert.Equal(t, []string{"dir1", "dir2", "a"}, childNames(t, root))

	// It also replaces the restriction of FilterGlob.
	_, err = root.FilterGlob("dir*/c")
	assert.Nil(t, err)
	assert.Equal(t, []string{"dir2"}, childNames(t, root))
	assert.Nil(t, root.SetFilter("*"))
	assert.Equal(t, []string{"dir1", "dir2", "a"}, childNames(t, root))
}

func TestGlobDialect(t *testing.T) {
	root, err := InitFileTree("testdata")
	assert.Nil(t, err)
	assert.Equal(t, glob.Go, root.GlobDialect())
	assert.NotNil(t, root.SetFilter("a["))
	assert.Nil(t, root.SetFilter("(a|b)"))
	assert.Equal(t, []string{"dir1", "dir2"}, childNames(t, root))

	root.SetGlobDialect(glob.Zsh)
	assert.Nil(t, root.SetFilter("^a(-.)"))
	assert.Equal(t, []string{"dir1", "dir2"}, childNames(t, root))
	assert.Equal(t, []string{"b"}, childNames(t, root.childrenByName["dir1"]))
	assert.Equal(t, "^a(-.)", root.Filter())
	assert.NotNil(t, root.SetFilter("(a"))
	assert.Equal(t, "^a(-.)", root.Filter())

	// A pattern without wildcards still matches any name containing it.
	assert.Nil(t, root.SetFilter(`\a`))
	assert.Equal(t, []string{"dir1", "dir2", "a"}, childNames(t, root))

	assert.True(t, root.HasWildcard("dir(1|2)/b"))
	assert.True(t, root.HasWildcard("dir1/(#i)B"))
	assert.False(t, root.HasWildcard("dir1/b"))
	assert.False(t, root.HasWildcard("dir1/b("))

	node, err := root.FilterGlob("dir(1|2)/(b|c)(-.)")
	assert.Nil(t, err)
	assert.Equal(t, "b", node.Name())
	assert.Equal(t, "(b|c)(-.)", root.Filter())
	assert.Equal(t, []string{"dir1", "dir2"}, childNames(t, root))
	assert.Equal(t, []string{"c"}, childNames(t, root.childrenByName["dir2"]))

	node, err = root.FilterGlob("dir1/(#i)B")
	assert.Nil(t, err)
	assert.Equal(t, "b", node.Name())

	// Only the last component has a wildcard and nothing matches.
	node, err = root.FilterGlob("dir2/*.(pdf|ps)")
	assert.Nil(t, err)
	assert.Equal(t, "dir2", node.Name())
	assert.Equal(t, "*.(pdf|ps)", root.Filter())

	root, err = InitFileTree("testdata")
	assert.Nil(t, err)
	root.SetGlobDialect(glob.Bash)
	node, err = root.FilterGlob("@(dir1|dir3)/*")
	assert.Nil(t, err)
	assert.Equal(t, "b", node.Name())
	assert.Equal(t, []string{"dir1"}, childNames(t, root))
	assert.Nil(t, root.SetFilter("!(a)"))
	assert.Equal(t, []string{"dir1", "dir2"}, childNames(t, root))
}

func TestTraverse(t *testing.T) {
	names := []string{}
	root, err := InitFileTree("testdata")
	assert.Nil(t, err)
	err = root.Traverse(false, nil, func(node *FileTree, _ int) error {
		names = append(names, node.Name())
		return nil
	})
	assert.ElementsMatch(t, []string{"testdata", "dir1", "dir2", "a", "b", "c"}, names)
}

func TestByTypeAndName(t *testing.T) {
	nodes := []*FileTree{}
	root, err := InitFileTree("testdata")
	assert.Nil(t, err)
	err = root.Traverse(false, nil, func(node *FileTree, _ int) error {
		nodes = append(nodes, node)
		return nil
	})
	sort.Slice(nodes, ByTypeAndName(nodes))
	names := []string{}
	for _, node := range nodes {
		names = append(names, node.Name())
	}
	assert.Equal(t, []string{"dir1", "dir2", "testdata", "a", "b", "c"}, names)
}

func TestPrevNext(t *testing.T) {
	tree, err := InitFileTree("testdata")
	assert.Nil(t, err)
	names := []string{tree.Name()}
	for {
		next, err := tree.Next(false, ByTypeAndName)
		assert.Nil(t, err)
		if next == nil {
			break
		}
		tree = next
		names = append(names, tree.Name())
	}
	for {
		prev, err := tree.Prev(false, ByTypeAndName)
		assert.Nil(t, err)
		if prev == nil {
			break
		}
		tree = prev
		names = append(names, tree.Name())
	}
	assert.Equal(t, []string{"testdata", "dir1", "b", "dir2", "c", "a", "c", "dir2", "b", "dir1", "testdata"}, names)
}

func TestFindPathPrefix(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"chapter.tex", "chapter.aux", "chapter.log"} {
		assert.Nil(t, os.WriteFile(filepath.Join(dir, name), nil, 0o644))
	}
	assert.Nil(t, os.Mkdir(filepath.Join(dir, "chap"), 0o755))

	// The first match in display order, directories first.
	root, err := InitFileTree(dir)
	assert.Nil(t, err)
	for i := 0; i < 10; i++ {
		node, err := root.FindPath("cha")
		assert.Nil(t, err)
		assert.Equal(t, "chap", node.Name())
		node, err = root.FindPath("chapter")
		assert.Nil(t, err)
		assert.Equal(t, "chapter.aux", node.Name())
	}

	// A match the filter does not hide comes first.
	assert.Nil(t, root.SetFilter("*.tex"))
	node, err := root.FindPath("chapter")
	assert.Nil(t, err)
	assert.Equal(t, "chapter.tex", node.Name())
	assert.Nil(t, root.SetFilter("*.pdf"))
	node, err = root.FindPath("chapter")
	assert.Nil(t, err)
	assert.Equal(t, "chapter.aux", node.Name())

	_, err = root.FindPath("x")
	assert.IsType(t, PathNotFound{}, err)
}

func TestDirsOnly(t *testing.T) {
	root, err := InitFileTree("testdata")
	assert.Nil(t, err)
	assert.False(t, root.DirsOnly())
	root.SetDirsOnly(true)
	assert.True(t, root.DirsOnly())
	assert.Equal(t, []string{"dir1", "dir2"}, childNames(t, root))
	assert.Equal(t, []string{}, childNames(t, root.childrenByName["dir1"]))

	// The filter does not bring files back, nor does replacing it end the
	// mode.
	assert.Nil(t, root.SetFilter("*"))
	assert.Equal(t, []string{"dir1", "dir2"}, childNames(t, root))
	_, err = root.FilterGlob("dir*/c")
	assert.Nil(t, err)
	assert.Equal(t, []string{}, childNames(t, root.childrenByName["dir2"]))
	assert.True(t, root.DirsOnly())

	root.SetDirsOnly(false)
	assert.Equal(t, []string{"c"}, childNames(t, root.childrenByName["dir2"]))
}
