# Go Bible practice

Small Go programs that don't work yet. You fix them one at a time, and the
runner in this folder tells you which rules hold and which don't.

You need Go 1.27 or newer (`go version` tells you) and a code editor.

## Start

Open a terminal in this folder:

```sh
go run . start    # copies the first exercise into my-work/ and prints the task
go run . run      # checks your code; a ✗ line shows what it returned and what was wanted
```

Every exercise begins with failing rules. Edit the file that `start` names, save
it, and press ENTER to check again. When all rules hold, press `n` for the next one.

## Other commands

```sh
go run . hint             # one more hint each time
go run . diff             # compare your code with the reference
go run . start checkout   # go to one exercise or track by name
go run . list             # every track and exercise
go run . doctor           # check that this computer has what you need
go run .                  # all commands
```

Some exercises look for data races. On Linux and Windows, Go needs a C compiler
such as gcc for that. `doctor` tells you whether yours works.

## Your files

Your code and your progress are in `my-work/`, on this computer only. The runner
sends nothing anywhere. `exercises/` holds the originals, so leave those as they are.

To update, unpack a newer download in another place and move `my-work/` into it.

The lessons are at https://golangbible.dev.
