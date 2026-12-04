# Architecture

The simulation package separates the model from its graphical and headless
entry points. `main.go` parses command-line options and builds a `simulation.Config`,
then either runs the graphical game or advances the world without rendering.

## World and agents

`World` owns the grid, agents, map, towns, random number generator, and
population counts. `New` validates the configuration, prepares the map and town
flow fields, places agents in safe unoccupied cells, and initializes the counts.
Each agent occupies one grid cell and has a health state, a home town, and a
travel mode.

Agents can be healthy, infectious, infected, immune, or dead. A healthy agent
exposed to an infectious or infected neighbour becomes infectious. After the contagious
period, the agent becomes infected; after the infection duration, it either
recovers to healthy or becomes immune after a subsequent infection. Infected
agents can also die according to the configured death chance.

## Simulation steps

The `Stepper` interface lets a world use either the serial or parallel update
strategy, selected by `Config.Mode`.

- **Serial** shuffles the agent order, then updates movement and infection
  sequentially.
- **Parallel** plans movement by tile, resolves competing cell claims, applies
  movement, evaluates health-state changes, and combines per-worker counts.

Both strategies advance the same world model. A fixed seed makes a run
repeatable within the selected mode; serial and parallel runs are not expected
to produce identical sequences.

## Movement and map

The map's mask is converted into a safe-cell lookup table used for agent
placement and movement. Towns have flow fields built with breadth-first search,
which guide travelling agents around blocked cells. Agents cycle through local,
outbound, visiting, and returning travel modes.

## Rendering and headless runs

The Ebitengine `Game` renders the map, towns, agents, and population statistics.
Its camera handles panning and zooming independently of the world model.
`RunHeadless` advances the same world without rendering and prints the final
population counts when infection ends or the step limit is reached.
