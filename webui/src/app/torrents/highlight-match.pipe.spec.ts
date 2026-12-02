import {
  extractHighlightTerms,
  HighlightMatchPipe,
} from "./highlight-match.pipe";

describe("HighlightMatchPipe", () => {
  const pipe = new HighlightMatchPipe();

  it("returns full text unmatched when query is empty", () => {
    expect(pipe.transform("Subtitles/english.srt", "")).toEqual([
      { text: "Subtitles/english.srt", matched: false },
    ]);
  });

  it("highlights matching terms case-insensitively", () => {
    expect(pipe.transform("Subtitles/English.Subtitle.srt", "sub srt")).toEqual(
      [
        { text: "Sub", matched: true },
        { text: "titles/English.", matched: false },
        { text: "Sub", matched: true },
        { text: "title.", matched: false },
        { text: "srt", matched: true },
      ],
    );
  });

  it("ignores negated and name-scoped terms while keeping file-scoped terms", () => {
    expect(
      extractHighlightTerms('name:matrix !sample file:"english sub" flac*'),
    ).toEqual(["english", "flac", "sub"]);
  });
});
