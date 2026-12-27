| Time | Who | What | URL |
| --- | --- | --- | --- |
| 0:00 | driver | Page "Agendawire" | `/` |
| 0:01 | driver | Page "LA Metro \| Agendawire" | `/agencies/la-metro` |
| 0:01 | script | Listen to a meeting: Open a past meeting from its agency page | `/agencies/la-metro` |
| 0:03 | script | Click link "Verify Seed Past Committee Meeting" | `/agencies/la-metro` |
| 0:04 | script | the meeting page offers Listen | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:04 | script | no audio is requested and no player shows before Listen | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:06 | script | Click button "Listen" | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:07 | script | Listen opens the player at the bottom and the audio plays | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:07 | script | the first sentence is highlighted | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:08 | script | Follow the transcript: Jump to a time, then let it play on | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:10 | script | Click link "Play from" | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:11 | script | choosing 1:00:00 moves the audio there and highlights that sentence | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:11 | script | the highlighted sentence is on screen, above the player | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:13 | script | Click button "Forward 15 seconds" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:14 | script | Click button "Forward 15 seconds" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:15 | script | Click button "Forward 15 seconds" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:15 | script | Forward 15 seconds, three times, moves the audio 45 seconds | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:16 | script | Click button "Speed 1 times" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:17 | script | Click button "Speed 1.5 times" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:18 | script | the speed button reaches 2x and the audio plays at 2x | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:19 | script | the highlight moves to the next sentence as the audio reaches it | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:20 | script | scrolling away stops following and offers a way back | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:22 | script | Click button "Back to 1:01:04" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:22 | script | the way back returns to the highlighted sentence and follows again | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:23 | script | Click button "Pause" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:24 | script | Pause stops the audio | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:25 | script | Click button "Close player" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:26 | script | closing the player leaves a button to resume from the same time | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:26 | script | On a phone: Resume, then open the full controls | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:29 | script | Click button "Resume from 1:01:08" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:29 | script | the audio resumes from where it stopped | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:31 | script | Click button "Open player" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:31 | script | the full controls open and fit the phone | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:32 | script | Click button "Close full controls" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:33 | script | closing the full controls keeps the audio playing | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:34 | script | Leaving the page: Playback stops | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:36 | script | Click link "LA Metro" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-3600` |
| 0:37 | script | going back to LA Metro stops the audio | `/agencies/la-metro` |
| 0:37 | script | When the audio fails: The request is blocked on purpose, then allowed | `/agencies/la-metro` |
| 0:39 | script | Page "Verify Seed Past Committee Meeting — LA Metro \| Agendawire" | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:40 | script | Click button "Listen" | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:40 | script | a failed load says so and links to the recording | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:42 | script | Click button "Play" | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:42 | script | Play tries again and the audio plays | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:43 | agent | Exploring: An agent tries what the script does not | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:45 | agent | Seeking with the slider | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:48 | agent | Choosing a sentence | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:50 | agent | Jumping the page while the audio plays | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:51 | agent | Click link "1:30:00" | `/meetings/22222222-2222-4222-8222-222222222222` |
| 0:53 | agent | Going to the end of the meeting | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 0:54 | agent | Type "8985" into textbox "Position in the meeting" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 0:55 | agent | Playing again from the end, with the keyboard | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 0:56 | agent | Press Tab on textbox "Position in the meeting" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 0:57 | agent | Press Enter on button "Play" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 0:59 | agent | Choosing a sentence | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 0:59 | agent | Click main "Agencies" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 1:01 | agent | Changing the speed, closing, then resuming | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 1:01 | agent | Click button "Speed 1 times" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 1:02 | agent | Click button "Close player" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 1:03 | agent | Press Enter on button "Resume from 2:02" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 1:04 | agent | Page "Verify Seed Past Committee Meeting — LA Metro \| Agendawire" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 1:05 | agent | Seeking inside the full controls on a phone | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 1:06 | agent | Click button "Listen" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 1:08 | agent | Click button "Open player" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 1:10 | agent | Click textbox "Position in the meeting" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 1:10 | agent | Type "4493" into textbox "Position in the meeting" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 1:12 | agent | Click button "Close player" | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
| 1:14 | agent | meeting-audio: problem found | `/meetings/22222222-2222-4222-8222-222222222222#transcript-1-5400` |
