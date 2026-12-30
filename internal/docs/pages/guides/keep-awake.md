# Keep your computer awake while agents work

> A computer that goes to sleep stops the agents on it. Turn on one switch and Bento keeps it awake until they finish, with the lid closed too.

Page: https://bento.threedots.tech/docs/guides/keep-awake/

Click the cup in the status bar and choose **Keep This Mac Awake While Agents Work** (**Keep This Computer Awake While Agents Work** on Linux). The switch is off until you turn it on.

![The menu over the cup in the status bar: Keeping this Mac awake, since 10:25, four agents with what each one does, and Keep This Mac Awake While Agents Work ticked over Keep the Display On Too and Settings….](/assets/docs/shots/guides/keep-awake/awake-menu.webp)

The cup's menu names the agents that keep the computer awake.

A command an agent left running counts as work too. The computer sleeps as usual about two minutes after the last of it ends, or once you quit Bento. The display can still turn off and lock.

## Battery, lid and display {#battery-lid-and-display}

The other switches are in Settings › Agents, under **This Mac**:

| Switch                                                                                          | Default                                                                            |
| ----------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------- |
| [**On battery too**](/docs/reference/settings/#computer.awake_on_battery)                       | Off. When it is on, Bento lets the computer sleep once the battery is down to 20%. |
| [**Also with the lid closed**](/docs/reference/settings/#computer.awake_lid_closed)             | On.                                                                                |
| [**Also while an agent waits for you**](/docs/reference/settings/#computer.awake_while_waiting) | Off. An agent that waits for your answer doesn’t keep the computer awake.          |
| [**Keep the display on too**](/docs/reference/settings/#computer.keep_display_on)               | Off.                                                                               |

An agent on a remote environment never keeps your computer awake, because it runs on another machine.

## Agents stopped by sleep {#agents-stopped-by-sleep}

![The notice This Mac slept for 8 h 50 min: It went on battery at 03:10 with its lid closed. 2 agents were working and go on now.](/assets/docs/shots/guides/keep-awake/awake-slept.webp)

After the computer wakes, a notice says why your agents stopped.

If the computer sleeps while agents work and the switch is on, a notice says how long it slept, how many agents were working and, on a Mac, why.
