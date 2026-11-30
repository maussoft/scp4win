package demo

import (
	"github.com/mevdschee/scp4win/internal/config"
	"github.com/mevdschee/scp4win/internal/remote"
)

// status is what the Status column shows for a sample file.
type status int

const (
	untouched  status = iota // never transferred: no status
	uploaded                 // uploaded from this computer: "Up to date"
	downloaded               // downloaded to this computer: "Up to date"
	changed                  // downloaded, then changed on the server: "Changed on server"
)

// sample is one made-up file.
type sample struct {
	path   string // below the connection's remote folder
	size   int64
	days   int    // last modified this many days ago...
	at     string // ...at this time of day
	status status
	text   string // content, for files that are nice to open (it sets the size)
}

// connection is a sample connection with the files in its remote folder.
type connection struct {
	profile config.Profile
	files   []sample
}

// connections are the sample connections; the first one opens at startup.
// Every connection ends up at the server in this process, whatever its host.
var connections = []connection{
	{
		profile: config.Profile{ID: "home", Name: "Home server", Host: "home.example.com", User: "alice",
			Root: "/srv/cloud", Auth: remote.AuthAuto},
		files: []sample{
			{path: "Documents/Contracts/Internet subscription.pdf", size: 188_211, days: 212, at: "10:05"},
			{path: "Documents/Contracts/Lease agreement.pdf", size: 2_254_490, days: 398, at: "16:41"},
			{path: "Documents/Taxes/Tax return 2024.pdf", size: 421_902, days: 580, at: "20:13"},
			{path: "Documents/Taxes/Tax return 2025.pdf", size: 446_573, days: 214, at: "21:02", status: uploaded},
			{path: "Documents/Cover letter.docx", size: 24_817, days: 45, at: "09:12", status: changed},
			{path: "Documents/Insurance policy.pdf", size: 325_644, days: 131, at: "11:30", status: downloaded},
			{path: "Documents/Resume.docx", size: 38_906, days: 44, at: "17:26", status: uploaded},

			{path: "Music/Evening jazz.mp3", size: 8_913_422, days: 301, at: "19:48"},
			{path: "Music/Morning run.mp3", size: 7_402_118, days: 301, at: "19:47"},
			{path: "Music/Road trip mix.mp3", size: 11_730_065, days: 153, at: "13:20"},

			{path: "Photos/Summer in Italy/IMG_2041.jpg", size: 4_415_733, days: 96, at: "21:14", status: uploaded},
			{path: "Photos/Summer in Italy/IMG_2042.jpg", size: 3_982_101, days: 96, at: "21:14", status: uploaded},
			{path: "Photos/Summer in Italy/IMG_2057.jpg", size: 5_120_874, days: 96, at: "21:15", status: uploaded},
			{path: "Photos/Summer in Italy/IMG_2063.jpg", size: 4_730_496, days: 96, at: "21:15", status: uploaded},
			{path: "Photos/Summer in Italy/IMG_2088.jpg", size: 4_098_327, days: 96, at: "21:16", status: uploaded},
			{path: "Photos/Winter hike/IMG_3310.jpg", size: 3_655_208, days: 9, at: "18:02"},
			{path: "Photos/Winter hike/IMG_3311.jpg", size: 3_871_940, days: 9, at: "18:02"},
			{path: "Photos/Winter hike/IMG_3318.jpg", size: 4_240_117, days: 9, at: "18:03"},
			{path: "Photos/Family portrait.png", size: 7_133_690, days: 62, at: "14:37", status: downloaded},

			{path: "Projects/Garden shed/Floor plan.pdf", size: 912_384, days: 27, at: "20:44", status: downloaded},
			{path: "Projects/Garden shed/Materials.xlsx", size: 19_332, days: 23, at: "08:51", status: changed},
			{path: "Projects/Garden shed/Sketch.png", size: 1_604_871, days: 30, at: "22:10"},
			{path: "Projects/Website/index.html", size: 6_204, days: 71, at: "23:05"},
			{path: "Projects/Website/logo.svg", size: 2_871, days: 75, at: "21:33"},
			{path: "Projects/Website/style.css", size: 3_390, days: 71, at: "23:04"},

			{path: "Videos/Birthday party.mp4", size: 259_814_552, days: 118, at: "12:26"},
			{path: "Videos/Drone footage.mp4", size: 1_412_005_876, days: 97, at: "09:40"},

			{path: "Holiday plans.docx", size: 31_744, days: 2, at: "20:18", status: changed},
			{path: "Household budget.xlsx", size: 49_203, days: 5, at: "19:31", status: uploaded},
			{path: "Meeting notes.txt", days: 1, at: "16:07", status: uploaded, text: "Meeting notes\r\n" +
				"\r\n" +
				"- The shed needs a building permit when it is over 10 m2.\r\n" +
				"- Ask for a second quote for the roof.\r\n" +
				"- Next meeting: first Tuesday of the month.\r\n"},
			{path: "Packing list.txt", days: 12, at: "07:55", text: "Packing list\r\n" +
				"\r\n" +
				"Passports\r\nTickets\r\nCharger\r\nSunscreen\r\nHiking boots\r\nFirst aid kit\r\n"},
			{path: "Passport scan.pdf", size: 1_288_530, days: 164, at: "10:42", status: downloaded},
			{path: "Presentation.pptx", size: 5_911_346, days: 16, at: "15:09"},
		},
	},
	{
		profile: config.Profile{ID: "office", Name: "Office", Host: "office.example.com", User: "team",
			Root: "/data/team", Auth: remote.AuthAuto},
		files: []sample{
			{path: "Clients/Acme/Contract.pdf", size: 604_112, days: 88, at: "11:16"},
			{path: "Clients/Acme/Proposal.docx", size: 142_736, days: 102, at: "15:52", status: uploaded},
			{path: "Clients/Globex/Quote.xlsx", size: 27_518, days: 6, at: "10:24", status: changed},
			{path: "Invoices/Invoice 1041.pdf", size: 81_307, days: 34, at: "09:02"},
			{path: "Invoices/Invoice 1042.pdf", size: 79_644, days: 20, at: "09:10"},
			{path: "Invoices/Invoice 1043.pdf", size: 84_920, days: 7, at: "09:04", status: uploaded},
			{path: "Marketing/Brochure.pdf", size: 3_870_225, days: 57, at: "14:45", status: downloaded},
			{path: "Marketing/Logo.png", size: 214_603, days: 240, at: "16:30"},
			{path: "Marketing/Product photo.jpg", size: 2_930_774, days: 58, at: "13:18"},
			{path: "Templates/Invoice template.xlsx", size: 18_250, days: 320, at: "10:00"},
			{path: "Templates/Letter template.docx", size: 21_664, days: 320, at: "10:01"},
			{path: "Price list.xlsx", size: 36_912, days: 3, at: "17:40", status: uploaded},
			{path: "Roadmap.pptx", size: 2_471_038, days: 13, at: "11:55", status: changed},
			{path: "Team handbook.pdf", size: 1_736_480, days: 190, at: "09:30", status: downloaded},
			{path: "Welcome.txt", days: 320, at: "09:58", text: "Welcome to the team folder.\r\n" +
				"\r\n" +
				"Put client work in Clients, one folder per client.\r\n"},
		},
	},
}
