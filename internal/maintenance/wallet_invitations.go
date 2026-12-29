package maintenance

const expireWalletInvitationsSQL = `
	UPDATE wallet_invitations
	SET status='EXPIRED', responded_at=$1
	WHERE status='PENDING' AND expires_at < $1`
