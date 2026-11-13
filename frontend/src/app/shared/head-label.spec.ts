import { headLabel } from './head-label';

describe('headLabel', () => {
  it('geeft de branch', () => {
    expect(headLabel({ branch: 'main', commit: 'a'.repeat(40), detached: false, unborn: false })).toBe('main');
  });

  it('meldt een branch zonder commits', () => {
    expect(headLabel({ branch: 'main', commit: '', detached: false, unborn: true })).toBe('main (nog geen commits)');
  });

  it('geeft bij een losgekoppelde HEAD de korte hash', () => {
    expect(headLabel({ branch: '', commit: '0123456789abcdef', detached: true, unborn: false })).toBe('losgekoppeld op 0123456');
  });
});
