const unavailable = 'Não foi possível confirmar um evento em andamento.'
const timestamp = value => Number.isSafeInteger(value) && value > 0

export function announcementEventBlock(kind, availability, now) {
  if (kind === 'custom') return ''
  const event = availability?.[kind]
  if (!event || event.allowed !== true) return typeof event?.reason === 'string' && event.reason.trim() ? event.reason : unavailable
  if (!timestamp(now) || !timestamp(event.checkedAt) || !timestamp(event.startsAt) || !timestamp(event.endsAt) || event.endsAt <= event.startsAt) return unavailable
  if (event.checkedAt > now) return 'A confirmação do evento não está válida. Atualize os comunicados.'
  if (now - event.checkedAt > 60) return 'A confirmação do evento expirou. Atualize os comunicados.'
  if (now < event.startsAt) return 'Aguarde o início do período de envio deste evento.'
  if (now >= event.endsAt) return 'Este evento terminou. Aguarde um evento em andamento.'
  return ''
}
