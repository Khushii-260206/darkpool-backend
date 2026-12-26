package orderbook

func (t *levelTree) nodes() []*levelNode {
	nodes := []*levelNode{}
	var collect func(*levelNode)
	collect = func(node *levelNode) {
		if node == nil {
			return
		}
		collect(node.left)
		nodes = append(nodes, node)
		collect(node.right)
	}
	collect(t.root)
	return nodes
}

func (t *levelTree) at(i int) *PriceLevel {
	return t.nodes()[i].level
}

func (t *levelTree) all() []*PriceLevel {
	levels := []*PriceLevel{}
	for _, node := range t.nodes() {
		levels = append(levels, node.level)
	}
	return levels
}
