# Contagion Simulation

A Go-based agent simulation rendered with [Ebitengine](https://ebitengine.org/). Agents move between towns on a map, spread infection to nearby healthy agents, and can recover, become immune, or die.

## Contributors
- Oliwier Jakubiec
- Darian Byrne
- Milosz Cwynar
- Sam Cardo
  
## Requirements

- Go 1.27 (the version declared in `go.mod`)
- Git, if you are cloning the repository

## Run

Clone the repository and run the graphical simulation from its root directory:

```bash
git clone https://github.com/Team-Contagious-Goons/Contagion-Simulation.git
cd Contagion-Simulation
go run .
```

The default simulation uses a 2000 × 2000 world with 65,000 agents and 100 initially infected agents. The map and its movement mask are loaded from `images/`.

### Controls

| Key | Action |
| --- | --- |
| Space | Pause or resume |
| N | Advance one step while paused |
| Arrow keys | Pan the view |
| `-` / `=` | Zoom out / in |

### Headless mode

Run without opening a window. The simulation stops when there are no active infections or when it reaches the step limit, then prints the final population counts.

```bash
go run . -headless
```

## Command-line options

| Option | Default | Description |
| --- | --- | --- |
| `-headless` | `false` | Run without a graphical window |
| `-max-steps` | `10000` | Maximum number of steps in headless mode |
| `-seed` | `42` | Random-number generator seed |
| `-mode` | `parallel` | Simulation mode: `serial` or `parallel` |
| `-workers` | `0` | Parallel worker count; `0` uses `GOMAXPROCS` |
| `-hide-dead` | `false` | Hide dead agents in the graphical view |

For example, run a seeded headless simulation in serial mode with a 500-step limit:

```bash
go run . -headless -mode serial -seed 123 -max-steps 500
```

## Agent states

| Colour | State |
| --- | --- |
| Light green | Healthy |
| Orange | Infectious |
| Red | Infected |
| Cyan | Immune |
| Dark grey | Dead |

Infectious and infected agents can spread infection to healthy agents in adjacent cells. Infection progresses through the infectious and infected states before an agent recovers; reinfection can result in immunity. The simulation also applies a configurable death chance.

## Project layout

- `main.go` — command-line options and application startup
- `simulation/` — world, agents, map, rendering, and serial/parallel simulation logic
- `test/` — tests and benchmarks
- `images/` — map image and movement mask

## Documentation site

The project guide, [architecture overview](docs/architecture.md), and
documentation comments in `simulation/` can be rendered as a searchable HTML
site with [Doxygen](https://www.doxygen.nl/).
Install Doxygen, then run this command from the repository root:

```bash
doxygen Doxyfile
```

Open `docs/html/index.html` to browse the site. Generated files are not
tracked by Git.

## Test

Run all tests with:

```bash
go test ./...
```

## License

This project is licensed under the GNU General Public License v3.0. See [LICENSE](LICENSE).
