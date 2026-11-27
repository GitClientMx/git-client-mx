import { StackOutcome, StackPlan, StackStep } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/** De stappen van het plan waar de app iets voor op de forge doet: een request maken of een basis omzetten. */
export function stackWork(plan: StackPlan): StackStep[] {

  return plan.steps.filter((step) => step.action === 'create' || step.action === 'retarget');
}

/** Wat een stap doet, in één regel voor de bevestiging. */
export function stackStepText(step: StackStep, plan: StackPlan): string {

  switch (step.action) {
    case 'create':
      return `Push ${step.branch} and create a ${plan.name} into ${step.base}`;
    case 'retarget':
      return `Change the base of #${step.number} from ${step.currentBase} to ${step.base}: its parent has landed`;
    case 'landed':
      return `#${step.number} is already merged`;
    case 'manual':
      return step.note;
    default:
      return step.note === '' ? `#${step.number} stays as it is` : `#${step.number}: ${step.note}`;
  }
}

/** De tekst van de bevestigknop. */
export function stackButtonText(plan: StackPlan): string {

  const work = stackWork(plan);
  const creating = work.filter((step) => step.action === 'create').length;
  const retargeting = work.length - creating;

  if (creating > 0 && retargeting > 0) {
    return `Create ${creating} and change ${retargeting}`;
  }

  return creating > 0 ? `Create ${plural(creating, plan.name)}` : `Change ${plural(retargeting, 'base')}`;
}

/** Waarom de knop niet kan; leeg als het wel kan. */
export function stackBlocker(plan: StackPlan): string {

  if (!plan.supported) {
    return 'The forge behind this remote is not one the app can open pull requests on.';
  }

  if (plan.blockers.length > 0) {
    return plan.blockers[0];
  }

  if (!plan.hasToken) {
    return `The app has no token for ${plan.where}. Add one in Settings to open ${plan.name}s.`;
  }

  return stackWork(plan).length === 0 ? 'Nothing to do: every branch of the stack already has a request with the right base.' : '';
}

/** De zin boven de stappen: wat er waar gebeurt, en wat er gebeurt als er één faalt. */
export function stackIntro(plan: StackPlan): string {

  const work = stackWork(plan);

  return `This changes ${plan.where} for ${plural(work.length, 'branch', 'branches')}, from the bottom of the stack up. `
    + `If one fails, the app stops there: what is already made stays open, the rest is not started, and the app removes nothing.`;
}

/** Hoe een stap afliep, voor de uitkomst. */
export function stackResultText(outcome: StackOutcome, index: number): string {

  const step = outcome.steps[index];
  const label = step.number > 0 ? ` #${step.number}` : '';

  switch (step.status) {
    case 'failed':
      return `${step.branch}: failed. ${step.detail}`;
    case 'skipped':
      return `${step.branch}: not started`;
    default:
      return step.action === 'create' ? `${step.branch}: created${label} into ${step.base}`
        : step.action === 'retarget' ? `${step.branch}: base changed to ${step.base}${label === '' ? '' : ` (${label.trim()})`}`
          : `${step.branch}: ${step.detail === '' ? 'left as it was' : step.detail}`;
  }
}
