---
title: Speak instead of type (Dictation)
description: Dictate a commit message, a question for the assistant, or a prompt for Claude Code. Your voice is turned into text on your own computer.
---

## The problem

Explaining *why* a change was made is easier said than typed, and a prompt for Claude Code is
often a few sentences. Typing them breaks your flow.

## Where the microphone is

- **Changes**: next to the label of the commit message. The text goes into the summary or the
  description, whichever you were in last.
- **Claude in the app**: next to Ask, in the box for your question.
- **Terminals**: in the bar of the terminals at the bottom. What you say is typed into the
  active Claude Code, without Enter, so you can read it first.
- **New agent**: next to the task you give the agent.

Click the microphone, speak, click again to stop. The button pulses red while it records. A
recording stops by itself after four minutes.

## Your voice stays on your computer

The app turns speech into text with [whisper.cpp](https://github.com/ggml-org/whisper.cpp), a
speech recognition program that runs locally. Nothing is sent to a server, not even the text.

The first click asks to download it once: the program (9 MB) and a model, into the folder `voice`
next to your settings. Both are checked against a fixed SHA-256 checksum; a file that does not match
is thrown away and never started.

To free the space again, use **Settings > General > Dictation > Remove speech recognition**. It
deletes the program and both models; the next dictation asks to download them again.

## Language and model

Next to the microphone are two small buttons. Click one to change it; the app remembers your choice.

- **Language**: **NL** (Dutch, the default), **EN** (English) or **AUTO**, which detects it from what
  you say. Detection often goes wrong on a short recording, so pick your language if you can.
- **Model**: **fast** (the default, 190 MB) or **best** (574 MB, much better at Dutch and about four
  times slower). Each model is downloaded the first time you use it.

## When it does not work

A problem shows up as a notification at the bottom right, above the status bar. It stays until you
close it with its cross or with Escape; F8 moves the focus to the notifications.

- **No microphone, or it is blocked**: check *Settings > Privacy > Microphone* in Windows, and that
  *Let desktop apps access your microphone* is on.
- **Nothing appears**: a recording with only silence or background noise is skipped on purpose,
  because whisper makes up text for silence.
- **No button**: dictation needs the desktop app on Windows (64 bit). In server mode and on other
  systems the button is hidden.
