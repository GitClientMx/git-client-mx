---
name: create-a-diagram-drawio
description: |
    Creates and edits diagrams with the draw.io plugin. Saves them as .drawio files in the @docs folder, using kebab-case names, A4 pages and the Verdana font, and then opens them in draw.io. Use when the user asks to draw, create, generate, update or extend a diagram, schematic or visual overview. Examples: flowcharts, architecture or system overviews, sequence diagrams, ERDs or data models, network or infrastructure diagrams, org charts, mind maps, process or data flow diagrams, and UML diagrams such as class or use case diagrams. Also use when the user mentions draw.io, diagrams.net or a .drawio file, or wants a process, system, structure or relationship explained visually. Do not use when the user explicitly asks for another format, such as Mermaid, PlantUML, ASCII art or a standalone image. Also do not use for plotting numeric data charts like bar, line or pie charts.
---

# Create a diagram

This skill is used to draw diagrams using the **draw.io plugin**. All diagrams are saved in the `@docs` folder by default, so that documentation and visuals are kept neatly together.

## When to use this skill

- The user asks for a diagram, schematic, flowchart, architecture overview, sequence diagram, ERD, organizational chart, mind map, network diagram, UML diagram, or other visual overview.
- The user explicitly refers to draw.io or wants a `.drawio` file.
- An existing or desired process, system, structure, relationship, or data model needs to be represented visually.
- The user wants to modify, extend, or improve an existing diagram.
- The user needs a visual explanation instead of (or alongside) a textual explanation.

## Instructions

1. **Always use the draw.io plugin** to generate or edit the diagram. Do not create diagrams in other formats (such as ASCII art, Mermaid, or standalone images) unless the user explicitly asks for it.

2. **Determine the right diagram type** based on the request, for example:
   - Flowchart for processes and workflows
   - Sequence diagram for interactions between components/actors
   - Architecture diagram for system overviews
   - ERD for data models
   - Organizational chart for organizational structures
   - Mind map for structuring ideas or concepts
   - Network diagram for infrastructure and connections
   - UML diagram for software design (class, use case, etc.)
   - Or another suitable diagram type based on the context

3. **Make the diagram clear and readable**:
   - Use clear labels and consistent naming.
   - Group related parts visually (e.g. with containers or colors).
   - Avoid unnecessary complexity; keep it well-organized.
   - Use arrows and directions consistently to make the flow or relationships clear.
   - The page size is at least A4. Decide for yourself whether it should be landscape or portrait.
   - Always maintain a page margin of at least 1.5 centimeters.
   - Use "Verdana" as the text font.

4. **Always save the file in the `@docs` folder**:
   - Check whether the `@docs` folder exists; create it if necessary.
   - Give the file a clear, descriptive name that reflects the content of the diagram (e.g. `@docs/login-flow.drawio` or `@docs/system-architectuur.drawio`).
   - Use kebab-case for file names.

5. **Confirm the result** to the user:
   - State which file was created and where it was saved.
   - Give a brief summary of what the diagram represents.

6. **Start Draw.io**
   - Open the created diagram in draw.io.

## Example

**User request:** "Can you make a diagram of the login process?"

**Action:**
1. Use the draw.io plugin to draw a flowchart of the login process (start → enter credentials → validation → success/error → end).
2. Save the file as `@docs/inlogproces.drawio`.
3. Tell the user: "The diagram of the login process has been created and saved in `@docs/inlogproces.drawio`."

## Example 2

**User request:** "Can you make an architecture diagram of our system? We have a frontend (React), a backend (Node.js API), and a database (PostgreSQL). The frontend talks to the backend via REST, and the backend to the database via SQL."

**Action:**
1. Use the draw.io plugin to draw an architecture diagram with three components: `Frontend (React)`, `Backend API (Node.js)`, and `Database (PostgreSQL)`.
2. Draw an arrow from `Frontend (React)` to `Backend API (Node.js)` labeled "REST", and an arrow from `Backend API (Node.js)` to `Database (PostgreSQL)` labeled "SQL".
3. Group the components visually (e.g. with colors per layer: presentation, application, data) and ensure sufficient white space and a landscape A4 format with a margin of at least 1.5 cm.
4. Save the file as `@docs/system-architectuur.drawio`.
5. Tell the user: "The architecture diagram has been created and saved in `@docs/system-architectuur.drawio`. It shows the three layers (frontend, backend, database) and their connections."