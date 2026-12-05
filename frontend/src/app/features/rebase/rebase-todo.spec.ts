import { RebaseAction } from '../../core/wails/backend';
import { rebaseCommit, rebasePlan } from '../../testing/rebase-fixture';
import { TodoItem, combinedMessage, initialTodo, moveItem, rewrittenPushed, todoChanged, todoGroups, todoProblems, todoSummary, toRequest } from './rebase-todo';

const { RebasePick: pick, RebaseReword: reword, RebaseEdit: edit, RebaseSquash: squash, RebaseFixup: fixup, RebaseDrop: drop } = RebaseAction;

/** De lijst van het standaardplan met deze stappen, op de oorspronkelijke volgorde. */
function todo(...actions: RebaseAction[]): TodoItem[] {

  return initialTodo(rebasePlan()).map((item, index) => ({ ...item, action: actions[index] ?? pick }));
}

describe('rebase-todo', () => {
  const plan = rebasePlan();
  const [one, two, three] = plan.commits.map((commit) => commit.hash);

  it('begint met elke commit als pick, op zijn plaats', () => {
    const items = initialTodo(plan);

    expect(items.map((item) => [item.commit.subject, item.action, item.message])).toEqual([
      ['one', pick, 'one\n\nbody of one'],
      ['two', pick, 'two'],
      ['three', pick, 'three'],
    ]);
    expect(todoChanged(plan, items)).toBe(false);
    expect(todoSummary(plan, items)).toEqual(['Nothing changes yet: choose what happens to the commits above.']);
  });

  it('verplaatst een regel en ziet dat de volgorde verandert', () => {
    const items = moveItem(initialTodo(plan), 2, 0);

    expect(items.map((item) => item.commit.subject)).toEqual(['three', 'one', 'two']);
    expect(todoChanged(plan, items)).toBe(true);
    expect(todoSummary(plan, items)).toEqual(['Change the order of the commits.']);
    expect(toRequest(plan, items, {}, false).steps.map((step) => step.hash)).toEqual([three, one, two]);
  });

  it('voegt squash en fixup samen met de commit erboven, ook over een drop heen', () => {
    const items = todo(pick, drop, squash);
    const groups = todoGroups(items);

    expect(groups).toEqual([{ head: 0, members: [2], squashed: true }]);
    expect(combinedMessage(items, groups[0])).toBe('one\n\nbody of one\n\nthree');
    expect(todoSummary(plan, items)).toEqual([
      'Combine “one” and “three” into one commit, with a new message.',
      'Drop “two”: the changes disappear from main.',
      'main will have 1 commit here instead of 3.',
    ]);

    // Fixups houden het bericht van de commit erboven; dat komt niet in het voorstel.
    expect(combinedMessage(todo(pick, fixup, squash), todoGroups(todo(pick, fixup, squash))[0])).toBe('one\n\nbody of one\n\nthree');
    expect(todoSummary(plan, todo(pick, fixup))).toContain('Combine “one” and “two” into one commit, keeping the message of “one”.');
  });

  it('zet het bericht van het geheel op de laatste regel van de groep', () => {
    const items = todo(reword, squash, fixup);
    const request = toRequest(plan, items, { [one]: 'samen' }, false);

    expect(request).toEqual({
      from: one,
      head: three,
      allowPushed: false,
      moveBranches: [],
      steps: [
        // Een reword bovenaan een squash wordt een pick: het bericht van het geheel vervangt het toch.
        { hash: one, action: pick, message: '' },
        { hash: two, action: squash, message: '' },
        { hash: three, action: fixup, message: 'samen' },
      ],
    });
  });

  it('geeft een reword zijn nieuwe bericht mee', () => {
    const items = todo(pick, reword, edit);

    items[1] = { ...items[1], message: 'twee, beter' };

    expect(toRequest(plan, items, {}, true).steps).toEqual([
      { hash: one, action: pick, message: '' },
      { hash: two, action: reword, message: 'twee, beter' },
      { hash: three, action: edit, message: '' },
    ]);
    expect(todoSummary(plan, items)).toEqual(['Reword “two”.', 'Stop after “three” so you can change it; then continue from the bar at the top.']);
  });

  it('noemt wat er nog niet klopt', () => {
    expect(todoProblems(todo(squash), {})).toEqual(['“one” has no commit above it to be combined with.']);
    expect(todoProblems(todo(drop, fixup), {})).toEqual(['“two” has no commit above it to be combined with.']);
    expect(todoProblems(todo(drop, drop, drop), {})).toEqual(['Keep at least one commit.']);
    expect(todoProblems(todo(pick, squash), { [one]: '  ' })).toEqual(['The combined commit of “one” needs a message.']);

    const reworded = todo(reword);

    reworded[0] = { ...reworded[0], message: '' };
    expect(todoProblems(reworded, {})).toEqual(['“one” needs a message.']);
    expect(todoProblems(todo(pick, reword, fixup), {})).toEqual([]);
  });

  it('weet welke gepushte commits herschreven worden', () => {
    const pushedPlan = rebasePlan({
      commits: [
        rebaseCommit({ hash: one, subject: 'one', pushed: true }),
        rebaseCommit({ hash: two, subject: 'two', pushed: true }),
        rebaseCommit({ hash: three, subject: 'three' }),
      ],
    });
    const items = initialTodo(pushedPlan);

    // Alleen wat nog niet gepusht is: de gepushte commits blijven staan.
    expect(rewrittenPushed(pushedPlan, items.map((item, index) => (index === 2 ? { ...item, action: reword } : item)))).toEqual([]);
    expect(rewrittenPushed(pushedPlan, moveItem(items, 2, 1)).map((commit) => commit.subject)).toEqual(['two']);
    expect(rewrittenPushed(pushedPlan, items.map((item, index) => (index === 0 ? { ...item, action: drop } : item))).length).toBe(2);
  });
});
