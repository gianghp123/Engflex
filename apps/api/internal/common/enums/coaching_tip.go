package enums

// CoachingTip is a closed set of pronunciation coaching-tip codes. The API
// returns the code, never prose: the web localizes it through Paraglide so
// the tip follows the learner's current UI locale, including on rehydrated
// results scored under another locale.
type CoachingTip string

const (
	CoachingTipFinalConsonant CoachingTip = "final_consonant"
	CoachingTipThetaToT       CoachingTip = "theta_to_t"
	CoachingTipEthToD         CoachingTip = "eth_to_d"
	CoachingTipEshToS         CoachingTip = "esh_to_s"
	CoachingTipChToTr         CoachingTip = "ch_to_tr"
	CoachingTipLToN           CoachingTip = "l_to_n"
	CoachingTipNgToN          CoachingTip = "ng_to_n"
	CoachingTipVToW           CoachingTip = "v_to_w"
	CoachingTipZToS           CoachingTip = "z_to_s"
	CoachingTipBToP           CoachingTip = "b_to_p"
	CoachingTipFToP           CoachingTip = "f_to_p"
	CoachingTipLongIToShortI  CoachingTip = "long_i_to_short_i"
	CoachingTipAeToE          CoachingTip = "ae_to_e"
	CoachingTipTToK           CoachingTip = "t_to_k"
	CoachingTipTToP           CoachingTip = "t_to_p"
	CoachingTipDToW           CoachingTip = "d_to_w"
	CoachingTipNgToL          CoachingTip = "ng_to_l"
)
