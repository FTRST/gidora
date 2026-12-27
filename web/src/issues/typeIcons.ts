import type { IconName } from '../ui/AppIcon.vue'

/** The drawings for issue types. A type's avatarId is the place here, from 1. */
export const typeIcons: { icon: IconName; label: string }[] = [
  { icon: 'task', label: 'types.iconTask' },
  { icon: 'bug', label: 'types.iconBug' },
  { icon: 'bookmark', label: 'types.iconBookmark' },
  { icon: 'star', label: 'types.iconStar' },
  { icon: 'flag', label: 'types.iconFlag' },
  { icon: 'bolt', label: 'types.iconBolt' },
  { icon: 'question', label: 'types.iconQuestion' },
  { icon: 'wrench', label: 'types.iconWrench' },
  { icon: 'document', label: 'types.iconDocument' },
  { icon: 'search', label: 'types.iconSearch' },
  { icon: 'bulb', label: 'types.iconBulb' },
  { icon: 'shield', label: 'types.iconShield' },
  { icon: 'subtask', label: 'types.iconSubtask' },
]
