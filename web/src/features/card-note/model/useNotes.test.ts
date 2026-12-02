import { describe, expect, it } from 'vitest';
import { noteBody, noteStep } from './useNotes';

describe('the step a note remembers', () => {
  it('is the current step as the steps bar shows it (first step 1), only while presenting a step', () => {
    expect(noteStep(true, 1)).toBe(2);
    expect(noteStep(true, 0)).toBe(1);
    expect(noteStep(true, null)).toBeUndefined(); // presenting the whole board
    expect(noteStep(false, 1)).toBeUndefined();
  });

  it('is sent with the note, and a note without one has no step key', () => {
    expect(noteBody('c3', 'make it red', noteStep(true, 1))).toEqual({ node: 'c3', text: 'make it red', step: 2 });
    expect(Object.keys(noteBody('c3', 'make it red', noteStep(false, 1)))).toEqual(['node', 'text']);
  });
});
