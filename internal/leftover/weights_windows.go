// Fitted on labelled projects, not set by hand. docs/subsystems/windows.md says
// how. The projects hold private talk, so they are not in this repository.

package leftover

var weights = [factCount]float64{
	0.64,  // made
	0.33,  // fetch
	0.30,  // unpack
	0.74,  // build
	-0.02, // render
	0.40,  // copying
	1.30,  // self:passing
	0.51,  // self:trying
	1.44,  // self:building
	0.54,  // self:bygone
	0.12,  // self:equipment
	0.39,  // self:unpacked
	-0.68, // self:handed
	-0.47, // self:project
	1.46,  // above:passing
	0.32,  // above:trying
	0.96,  // above:building
	0.50,  // above:bygone
	0.03,  // above:equipment
	0.45,  // above:unpacked
	-0.77, // above:handed
	-0.30, // above:project
	0.38,  // program
	-1.06, // media
	-0.31, // picture
	-1.14, // model
	-0.11, // data
	-1.37, // source
	-0.84, // text
	0.59,  // archive
	-1.48, // office
	0.52,  // aged
	0.02,  // twin
	0.46,  // size
	0.38,  // many
	0.17,  // deep
	0.78,  // burst
	-1.45, // final
	-0.26, // final-near
	-1.03, // final-inside
	-0.87, // user
	-0.44, // user-inside
	0.00,  // named
	-0.73, // later
	-0.61, // sessions
	0.97,  // quiet
	-2.24, // own
	0.00,  // docs
	-1.07, // needs
	0.00,  // cited
	-1.44, // above-needs
	-0.95, // above-later
	-0.29, // near-needs
	0.41,  // successor
	0.27,  // never
	-1.98, // stay
}

const bias = -1.10
