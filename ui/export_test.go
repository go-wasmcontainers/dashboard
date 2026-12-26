package ui

// SoundToggle reports the speaker of a node of the topology graph (there is
// none without a sound stream) and Speak clicks it.
func (s *Scene) SoundToggle(node string) (on, ok bool) {
	for _, n := range s.tModel.Nodes.Slice() {
		if n.ID == node && len(n.Toggles) == 1 {
			return n.Toggles[0].On, true
		}
	}
	return false, false
}

// Speak clicks the speaker of a node.
func (s *Scene) Speak(node string) { s.tGraph.OnToggle(node, topoSoundToggle) }
