// Sample designs. pmo has no kind for a design yet, so the Designs panel shows this data and not the store.
window.PMO_DESIGNS = {
  note: "Sample data. pmo has no kind for a design or a prototype yet (issue designs-unmanaged), so this panel shows what it would hold.",
  designs: [
    {
      id: "design:page",
      title: "The page of pmo",
      question: "How should one page show a project to a person?",
      stage: "picked",
      answers: ["page-design-rejected", "page-tree-mixes-kinds"],
      draws: ["html-page"],
      options: [
        { name: "A Line", line: "The roadmap is a line and a checkpoint is a station.", file: "../page-options.html#a" },
        { name: "B Workbench", line: "Three panes: the panels, an outline and the selected item.", file: "../page-options.html#b", picked: true },
        { name: "C Briefing", line: "The first screen is a few sentences.", file: "../page-options.html#c" },
      ],
      screens: [
        { name: "Roadmap", hash: "#" },
        { name: "Features, list", hash: "#panel=features" },
        { name: "Features, board", hash: "#panel=features&view=board" },
        { name: "Features, matrix", hash: "#panel=features&view=matrix" },
        { name: "Issues, list", hash: "#panel=issues" },
        { name: "Issues, board", hash: "#panel=issues&view=board" },
        { name: "Designs", hash: "#panel=designs" },
        { name: "Docs", hash: "#panel=docs" },
        { name: "Search", hash: "#panel=search&q=merge" },
        { name: "Dark theme", hash: "#theme=dark" },
      ],
    },
    {
      id: "design:designs-in-store",
      title: "Designs and prototypes in the store",
      question: "How does pmo keep a design question, its options and its prototype files?",
      stage: "question",
      answers: ["designs-unmanaged"],
      draws: [],
      options: [],
      screens: [],
    },
  ],
};
