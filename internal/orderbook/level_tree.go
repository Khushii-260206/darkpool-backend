package orderbook

type levelTree struct {
	root *levelNode
	size int
	free []*levelNode
}

type levelNode struct {
	key         int64
	level       *PriceLevel
	left, right *levelNode
	height      int
}

func (t *levelTree) len() int {
	return t.size
}

func (t *levelTree) insert(key int64, level *PriceLevel) {
	var insert func(*levelNode) *levelNode
	insert = func(node *levelNode) *levelNode {
		if node == nil {
			t.size++
			return t.newNode(key, level)
		}
		switch {
		case key < node.key:
			node.left = insert(node.left)
		case key > node.key:
			node.right = insert(node.right)
		default:
			node.level = level
			return node
		}
		return balance(node)
	}
	t.root = insert(t.root)
}

func (t *levelTree) newNode(key int64, level *PriceLevel) *levelNode {
	node := &levelNode{}
	if last := len(t.free) - 1; last >= 0 {
		node, t.free = t.free[last], t.free[:last]
	}
	*node = levelNode{key: key, level: level, height: 1}
	return node
}

func (t *levelTree) release(node *levelNode) {
	if len(t.free) < maxPooled {
		*node = levelNode{}
		t.free = append(t.free, node)
	}
}

func (t *levelTree) remove(key int64) {
	var remove func(*levelNode, int64) *levelNode
	remove = func(node *levelNode, key int64) *levelNode {
		if node == nil {
			return nil
		}
		switch {
		case key < node.key:
			node.left = remove(node.left, key)
		case key > node.key:
			node.right = remove(node.right, key)
		default:
			if node.left == nil || node.right == nil {
				child := node.left
				if child == nil {
					child = node.right
				}
				t.size--
				t.release(node)
				return child
			}
			next := node.right
			for next.left != nil {
				next = next.left
			}
			node.key, node.level = next.key, next.level
			node.right = remove(node.right, next.key)
		}
		return balance(node)
	}
	t.root = remove(t.root, key)
}

func (t *levelTree) first() (*PriceLevel, bool) {
	node := t.root
	if node == nil {
		return nil, false
	}
	for node.left != nil {
		node = node.left
	}
	return node.level, true
}

func (t *levelTree) walk(visit func(key int64, level *PriceLevel) bool) {
	var walk func(*levelNode) bool
	walk = func(node *levelNode) bool {
		if node == nil {
			return true
		}
		return walk(node.left) && visit(node.key, node.level) && walk(node.right)
	}
	walk(t.root)
}

func height(node *levelNode) int {
	if node == nil {
		return 0
	}
	return node.height
}

func balance(node *levelNode) *levelNode {
	node.height = 1 + max(height(node.left), height(node.right))
	switch skew := height(node.left) - height(node.right); {
	case skew > 1:
		if height(node.left.left) < height(node.left.right) {
			node.left = rotateLeft(node.left)
		}
		return rotateRight(node)
	case skew < -1:
		if height(node.right.right) < height(node.right.left) {
			node.right = rotateRight(node.right)
		}
		return rotateLeft(node)
	}
	return node
}

func rotateLeft(node *levelNode) *levelNode {
	top := node.right
	node.right, top.left = top.left, node
	node.height = 1 + max(height(node.left), height(node.right))
	top.height = 1 + max(height(top.left), height(top.right))
	return top
}

func rotateRight(node *levelNode) *levelNode {
	top := node.left
	node.left, top.right = top.right, node
	node.height = 1 + max(height(node.left), height(node.right))
	top.height = 1 + max(height(top.left), height(top.right))
	return top
}
